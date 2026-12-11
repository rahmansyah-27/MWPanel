# Lakas MWPanel fork

This fork keeps the upstream project structure and adds fixes needed by the
Lakas deployment.

## Fixed in the first custom image

- Persist the RouterOS REST `is_ssl` setting in the database.
- Restore HTTP or HTTPS correctly after an application restart.
- Allow the Edit Server form to update SSL and retain the existing password
  when the password field is left empty.
- Verify server availability through the configured client and protocol.
- Keep unavailable servers visible with an accurate status.
- Select the first active server deterministically for features that have not
  yet been made server-aware.

## Multi-server boundary

The upstream data model does not associate interfaces, peers, pools, queues,
schedulers, sessions, or traffic records with a server. The current custom
image therefore remains a single-active-router manager. Full multi-router
support requires a data migration and server scoping across every related API,
job, and UI query.

## Image

GitHub Actions publishes the custom image to:

`ghcr.io/rahmansyah-27/mwpanel:custom-latest`
