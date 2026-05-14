package server

import (
	"bytes"
	"log"
	"net/http"
	"time"

	"github.com/soyacen/cas/internal/xmlutil"
)

// logoutHandler handles GET /logout.
func (s *Server) logoutHandler(w http.ResponseWriter, r *http.Request) {
	// Read TGC cookie
	cookie, err := r.Cookie(TGTCookieName)
	if err != nil {
		// No TGC - just show logout page
		s.templates.ExecuteTemplate(w, "logout.html", nil)
		return
	}

	// Find TGT
	tgt, err := s.store.GetTicketByTicketID(cookie.Value)
	if err != nil || tgt == nil {
		// TGT not found - clear cookie and show logout page
		s.clearTGTCookie(w)
		s.templates.ExecuteTemplate(w, "logout.html", nil)
		return
	}

	// Send SLO notifications to all services that received an ST for this TGT
	s.sendSLONotification(tgt.TicketID)

	// Delete TGT and all child STs
	if err := s.store.DeleteTicket(tgt.TicketID); err != nil {
		log.Printf("delete TGT %s: %v", tgt.TicketID, err)
	}
	sts, _ := s.store.GetSTsByParentTGT(tgt.TicketID)
	for _, st := range sts {
		s.store.DeleteTicket(st.TicketID)
	}

	// Clear TGC cookie
	s.clearTGTCookie(w)

	// Check for service redirect
	service := r.URL.Query().Get("service")
	if service != "" {
		http.Redirect(w, r, service, http.StatusFound)
		return
	}

	s.templates.ExecuteTemplate(w, "logout.html", nil)
}

func (s *Server) clearTGTCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     TGTCookieName,
		Value:    "",
		Path:     "/",
		Domain:   s.cfg.Domain,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// sendSLONotification sends SAML LogoutRequest to all services that received
// an ST for the given TGT.
func (s *Server) sendSLONotification(tgtTicketID string) {
	sts, err := s.store.GetSTsByParentTGT(tgtTicketID)
	if err != nil {
		log.Printf("get STs for SLO: %v", err)
		return
	}

	seen := make(map[string]bool)
	for _, st := range sts {
		if !st.ServiceURL.Valid || seen[st.ServiceURL.String] {
			continue
		}
		seen[st.ServiceURL.String] = true

		svc, err := s.store.GetServiceByURL(st.ServiceURL.String)
		if err != nil || svc == nil {
			continue
		}

		body, err := xmlutil.BuildLogoutRequestXML(st.TicketID)
		if err != nil {
			log.Printf("build SLO request for %s: %v", svc.SLOURL, err)
			continue
		}

		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Post(svc.SLOURL, "text/xml", bytes.NewReader(body))
		if err != nil {
			log.Printf("send SLO to %s: %v", svc.SLOURL, err)
			continue
		}
		resp.Body.Close()
		log.Printf("SLO sent to %s for ST %s", svc.SLOURL, st.TicketID)
	}
}
