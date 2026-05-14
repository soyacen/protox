package client

import (
	"context"
	"net/http"
	"net/url"
)

type contextKey string

const (
	// UserKey is the context key for the authenticated username.
	UserKey contextKey = "cas_user"
	// SessionCookieName is the cookie name for the local session.
	SessionCookieName = "CAS_SESSION"
)

// RequireAuth returns an http.Handler that checks for a valid local session.
// If no valid session, redirects to CAS login.
func (c *Client) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check for session cookie
		cookie, err := r.Cookie(SessionCookieName)
		if err == nil && cookie.Value != "" {
			sess := c.sessions.Get(cookie.Value)
			if sess != nil {
				// Valid session - add username to context and proceed
				ctx := context.WithValue(r.Context(), UserKey, sess.User)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
		}

		// No valid session - redirect to CAS login
		callbackURL := c.cfg.ServiceURL + "/cas/callback?redirect=" + url.QueryEscape(r.URL.RequestURI())
		loginURL := c.cfg.CASServerURL + "/login?service=" + url.QueryEscape(callbackURL)
		http.Redirect(w, r, loginURL, http.StatusFound)
	})
}

// GetUsername extracts the username from the request context.
func GetUsername(r *http.Request) string {
	if v := r.Context().Value(UserKey); v != nil {
		return v.(string)
	}
	return ""
}
