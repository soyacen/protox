package client

import (
	"time"

	"github.com/soyacen/cas/internal/session"
)

// Config holds CAS client configuration.
type Config struct {
	CASServerURL string        // e.g. "http://cas.qiandu.com:8443"
	ServiceURL   string        // e.g. "http://www.qiandu.com:8081"
	SessionTTL   time.Duration // local session lifetime, default 30m
}

// Client is a CAS client that provides authentication middleware and session management.
type Client struct {
	cfg      *Config
	sessions *session.Store
}

// New creates a new CAS client.
func New(cfg *Config) *Client {
	if cfg.SessionTTL == 0 {
		cfg.SessionTTL = 30 * time.Minute
	}
	return &Client{
		cfg:      cfg,
		sessions: session.NewStore(),
	}
}

// Sessions returns the session store.
func (c *Client) Sessions() *session.Store {
	return c.sessions
}

// Config returns the client configuration.
func (c *Client) Config() *Config {
	return c.cfg
}
