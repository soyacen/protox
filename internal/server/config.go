package server

import "time"

// Config holds CAS server configuration.
type Config struct {
	Addr         string        // listen address, e.g. ":8443"
	Domain       string        // CAS server domain, e.g. "cas.qiandu.com"
	DBPath       string        // SQLite database path, e.g. "./data/cas.db"
	TGTTTL       time.Duration // TGT lifetime, default 2h
	STTTL        time.Duration // ST lifetime, default 10s
	SecureCookie bool          // set Secure flag on cookies (requires HTTPS)
}

// DefaultConfig returns a Config with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		Addr:         ":8443",
		Domain:       "cas.qiandu.com",
		DBPath:       "./data/cas.db",
		TGTTTL:       2 * time.Hour,
		STTTL:        10 * time.Second,
		SecureCookie: false,
	}
}

const (
	// TGTCookieName is the cookie name for the Ticket Granting Cookie.
	TGTCookieName = "TGC"
	// CSRFTokenLength is the length of CSRF tokens.
	CSRFTokenLength = 32
)
