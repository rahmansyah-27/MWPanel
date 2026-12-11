package common

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/maahdima/mwp/api/dataservice/model"
	"github.com/maahdima/mwp/api/http/schema"
	"github.com/maahdima/mwp/api/utils"
	"github.com/maahdima/mwp/api/utils/httphelper"
)

type MwpClient struct {
	db      *gorm.DB
	mu      sync.RWMutex
	clients map[string]*httphelper.Client
	logger  *zap.Logger
}

func NewMwpClient(db *gorm.DB) *MwpClient {
	return &MwpClient{
		db:      db,
		mu:      sync.RWMutex{},
		clients: make(map[string]*httphelper.Client),
		logger:  zap.L().Named("mwpClients"),
	}
}

// IsConnected Check if the specified client is connected (not nil)
func (c *MwpClient) IsConnected(serverName *string) bool {
	client := c.GetClient(serverName)
	if client == nil {
		return false
	}

	var identity struct {
		Name string `json:"name"`
	}
	if err := client.Get(context.Background(), DeviceIdentityPath, &identity); err != nil {
		c.logger.Error("HTTP request to mikrotik REST API failed", zap.Error(err))
		return false
	}

	return true
}

// GetClient Get client for a specific server
func (c *MwpClient) GetClient(serverName *string) *httphelper.Client {
	if serverName == nil {
		var server model.Server
		if err := c.db.Where("is_active = ?", true).Order("id ASC").First(&server).Error; err != nil {
			c.logger.Error("Failed to fetch active server from database", zap.Error(err))
			return nil
		}
		serverName = &server.Name
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	if client, ok := c.clients[utils.DerefString(serverName)]; ok {
		return client
	}

	zap.L().Error("client not found in mwp clients", zap.String("serverName", utils.DerefString(serverName)))
	return nil
}

// SetClient Set or update the client for a specific server
func (c *MwpClient) SetClient(serverData *schema.CreateServerRequest) {
	c.SetServerClient(model.Server{
		Name:      serverData.Name,
		IPAddress: serverData.IPAddress,
		APIPort:   int(utils.ParseStringToInt(serverData.APIPort)),
		IsSSL:     serverData.IsSSL != nil && *serverData.IsSSL,
		Username:  serverData.Username,
		Password:  serverData.Password,
	})
}

func (c *MwpClient) SetServerClient(server model.Server) {
	c.mu.Lock()
	defer c.mu.Unlock()

	protocol := "http"
	if server.IsSSL {
		protocol = "https"
	}

	client, err := httphelper.NewClient(httphelper.Config{
		BaseURL:            fmt.Sprintf("%s://%s:%d/rest", protocol, server.IPAddress, server.APIPort),
		Username:           server.Username,
		Password:           server.Password,
		InsecureSkipVerify: false,
		Timeout:            30 * time.Second,
	})
	if err != nil {
		c.logger.Panic("Failed to create HTTP client", zap.Error(err))
	}

	c.clients[server.Name] = client
}

// InitClient Set or update the client for a specific server
func (c *MwpClient) InitClient() {
	c.mu.Lock()
	defer c.mu.Unlock()

	var servers []model.Server
	if err := c.db.Find(&servers).Error; err != nil {
		c.logger.Error("Failed to fetch servers from database", zap.Error(err))
		return
	}

	for _, server := range servers {
		protocol := "http"
		if server.IsSSL {
			protocol = "https"
		}
		client, err := httphelper.NewClient(httphelper.Config{
			BaseURL:  fmt.Sprintf("%s://%s:%d/rest", protocol, server.IPAddress, server.APIPort),
			Username: server.Username,
			Password: server.Password,
			Timeout:  30 * time.Second,
		})
		if err != nil {
			c.logger.Error("Failed to create HTTP client", zap.String("serverName", server.Name), zap.Error(err))
			continue
		}
		c.clients[server.Name] = client
	}
}

// DeleteClient Remove the client for a specific server
func (c *MwpClient) DeleteClient(serverName string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.clients, serverName)
}
