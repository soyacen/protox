package client

import (
	"io"
	"log"
	"net/http"

	"github.com/soyacen/cas/internal/xmlutil"
)

// SLOHandler handles POST /cas/slo - receives SAML LogoutRequest from CAS server.
func (c *Client) SLOHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			log.Printf("SLO: read body: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		defer r.Body.Close()

		// Parse SAML LogoutRequest
		sessionIndex, err := xmlutil.ParseLogoutRequest(body)
		if err != nil {
			log.Printf("SLO: parse logout request: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		// Destroy local session by ST
		c.sessions.DeleteByST(sessionIndex)
		log.Printf("SLO: destroyed session for ST %s", sessionIndex)

		w.WriteHeader(http.StatusOK)
	})
}
