package client

import (
	"io"
	"log"
	"net/http"
	"net/url"

	"github.com/soyacen/cas/internal/xmlutil"
)

// CallbackHandler handles GET /cas/callback?ticket=ST-xxx&redirect=/private
func (c *Client) CallbackHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ticketID := r.URL.Query().Get("ticket")
		redirect := r.URL.Query().Get("redirect")
		if redirect == "" {
			redirect = "/"
		}

		if ticketID == "" {
			http.Error(w, "missing ticket parameter", http.StatusBadRequest)
			return
		}

		// Validate ST with CAS server back-channel
		serviceURL := c.cfg.ServiceURL + "/cas/callback?redirect=" + url.QueryEscape(redirect)
		validateURL := c.cfg.CASServerURL + "/serviceValidate?service=" + url.QueryEscape(serviceURL) + "&ticket=" + url.QueryEscape(ticketID)

		resp, err := http.Get(validateURL)
		if err != nil {
			log.Printf("validate ticket: %v", err)
			http.Error(w, "authentication service unavailable", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			log.Printf("read validate response: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		// Parse XML response
		srvResp, err := xmlutil.ParseServiceValidateResponse(body)
		if err != nil {
			log.Printf("parse validate response: %v", err)
			http.Error(w, "invalid response from CAS server", http.StatusInternalServerError)
			return
		}

		if srvResp.Failure != nil {
			log.Printf("ticket validation failed: %s - %s", srvResp.Failure.Code, srvResp.Failure.Message)
			http.Error(w, "authentication failed: "+srvResp.Failure.Message, http.StatusUnauthorized)
			return
		}

		if srvResp.Success == nil {
			http.Error(w, "unexpected response from CAS server", http.StatusInternalServerError)
			return
		}

		username := srvResp.Success.User

		// Create local session
		sess := c.sessions.Create(username, ticketID, c.cfg.SessionTTL)

		// Set session cookie
		http.SetCookie(w, &http.Cookie{
			Name:     SessionCookieName,
			Value:    sess.ID,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   int(c.cfg.SessionTTL.Seconds()),
		})

		// Redirect to original page
		http.Redirect(w, r, redirect, http.StatusFound)
	})
}
