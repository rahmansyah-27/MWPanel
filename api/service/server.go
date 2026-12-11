package service

import (
	"context"
	"fmt"
	"strconv"

	"github.com/maahdima/mwp/api/adaptor/mikrotik"
	"github.com/maahdima/mwp/api/common"
	"github.com/maahdima/mwp/api/dataservice/model"
	"github.com/maahdima/mwp/api/http/schema"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

type Server struct {
	db              *gorm.DB
	mwpClient       *common.MwpClient
	mikrotikAdaptor *mikrotik.Adaptor
	logger          *zap.Logger
}

func NewServerService(db *gorm.DB, mwpClients *common.MwpClient, mikrotikAdaptor *mikrotik.Adaptor) *Server {
	return &Server{
		db:              db,
		mwpClient:       mwpClients,
		mikrotikAdaptor: mikrotikAdaptor,
		logger:          zap.L().Named("ServerService"),
	}
}

func (s *Server) ToggleServerStatus(id uint) (*schema.ServerResponse, error) {
	var server model.Server
	if err := s.db.First(&server, id).Error; err != nil {
		s.logger.Error("failed to find server by ID", zap.Uint("id", id), zap.Error(err))
		return nil, err
	}

	server.IsActive = !server.IsActive

	if err := s.db.Save(&server).Error; err != nil {
		s.logger.Error("failed to update server status", zap.Error(err))
		return nil, err
	}

	status := schema.NotAvailableServer
	if server.IsActive && s.mwpClient.IsConnected(&server.Name) {
		status = schema.AvailableServer
	}

	return serverResponse(server, status), nil
}

func (s *Server) CreateServer(req *schema.CreateServerRequest) (*schema.ServerResponse, error) {
	apiPort, err := strconv.Atoi(req.APIPort)
	if err != nil {
		s.logger.Error("invalid API port", zap.Error(err))
		return nil, err
	}

	s.mwpClient.SetClient(req)

	_, err = s.mikrotikAdaptor.FetchDeviceIdentityFrom(context.Background(), &req.Name)
	if err != nil {
		s.logger.Error("failed to connect to device when creating a new server", zap.Error(err))
		s.mwpClient.DeleteClient(req.Name)
		return nil, err
	}

	server := model.Server{
		Comment:   req.Comment,
		Name:      req.Name,
		IPAddress: req.IPAddress,
		APIPort:   apiPort,
		IsSSL:     req.IsSSL != nil && *req.IsSSL,
		Username:  req.Username,
		Password:  req.Password,
	}

	if err := s.db.Create(&server).Error; err != nil {
		s.logger.Error("failed to create server record", zap.Error(err))
		return nil, err
	}

	return serverResponse(server, schema.AvailableServer), nil
}

func (s *Server) GetServers() (*[]schema.ServerResponse, error) {
	var servers []model.Server
	if err := s.db.Find(&servers).Error; err != nil {
		s.logger.Error("failed to fetch servers from database", zap.Error(err))
		return nil, err
	}

	var serverResponses []schema.ServerResponse
	for _, server := range servers {
		s.mwpClient.SetServerClient(server)
		status := schema.NotAvailableServer
		if server.IsActive && s.mwpClient.IsConnected(&server.Name) {
			status = schema.AvailableServer
		}
		serverResponses = append(serverResponses, *serverResponse(server, status))
	}

	return &serverResponses, nil
}

func (s *Server) UpdateServer(id uint, req *schema.UpdateServerRequest) (*schema.ServerResponse, error) {
	var server model.Server
	if err := s.db.First(&server, id).Error; err != nil {
		s.logger.Error("failed to find server by ID", zap.Uint("id", id), zap.Error(err))
		return nil, err
	}

	original := server
	if req.Comment != nil {
		server.Comment = req.Comment
	}
	if req.Name != nil && *req.Name != "" {
		server.Name = *req.Name
	}
	if req.IPAddress != nil && *req.IPAddress != "" {
		server.IPAddress = *req.IPAddress
	}
	if req.APIPort != nil && *req.APIPort != "" {
		apiPort, err := strconv.Atoi(*req.APIPort)
		if err != nil {
			s.logger.Error("invalid API port", zap.Error(err))
			return nil, err
		}
		server.APIPort = apiPort
	}
	if req.IsSSL != nil {
		server.IsSSL = *req.IsSSL
	}
	if req.Username != nil && *req.Username != "" {
		server.Username = *req.Username
	}
	if req.Password != nil && *req.Password != "" {
		server.Password = *req.Password
	}

	s.mwpClient.SetServerClient(server)
	if !s.mwpClient.IsConnected(&server.Name) {
		s.mwpClient.DeleteClient(server.Name)
		s.mwpClient.SetServerClient(original)
		return nil, fmt.Errorf("failed to connect to updated server")
	}

	if err := s.db.Save(&server).Error; err != nil {
		s.logger.Error("failed to update server record", zap.Error(err))
		s.mwpClient.DeleteClient(server.Name)
		s.mwpClient.SetServerClient(original)
		return nil, err
	}
	if original.Name != server.Name {
		s.mwpClient.DeleteClient(original.Name)
	}

	return serverResponse(server, schema.AvailableServer), nil
}

func serverResponse(server model.Server, status schema.ServerStatus) *schema.ServerResponse {
	return &schema.ServerResponse{
		Id:        server.ID,
		Comment:   server.Comment,
		Name:      server.Name,
		IPAddress: server.IPAddress,
		APIPort:   strconv.Itoa(server.APIPort),
		IsSSL:     server.IsSSL,
		Username:  server.Username,
		IsActive:  server.IsActive,
		Status:    status,
	}
}

func (s *Server) DeleteServer(id uint) error {
	var server model.Server
	if err := s.db.First(&server, id).Error; err != nil {
		s.logger.Error("failed to find server by ID", zap.Uint("id", id), zap.Error(err))
		return err
	}

	if err := s.db.Unscoped().Delete(&server).Error; err != nil {
		s.logger.Error("failed to delete server record", zap.Error(err))
		return err
	}

	return nil
}

func (s *Server) GetServersData() (*schema.ServerStatsResponse, error) {
	var totalServers int64
	if err := s.db.Model(&model.Server{}).Count(&totalServers).Error; err != nil {
		s.logger.Error("failed to count total servers", zap.Error(err))
		return nil, err
	}

	var activeServers int64
	if err := s.db.Model(&model.Server{}).Where("is_active = ?", true).Count(&activeServers).Error; err != nil {
		s.logger.Error("failed to count active servers", zap.Error(err))
		return nil, err
	}

	return &schema.ServerStatsResponse{
		TotalServers:  int(totalServers),
		ActiveServers: int(activeServers),
	}, nil
}
