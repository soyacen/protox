package server

import (
	"fmt"
	"net/http"
	"time"

	"github.com/soyacen/cas/internal/ticket"
	"github.com/soyacen/cas/internal/xmlutil"
)

// validateHandler handles GET /validate (CAS 1.0).
// Returns plain text: "yes\nusername" or "no\n\n".
func (s *Server) validateHandler(w http.ResponseWriter, r *http.Request) {
	stID := r.URL.Query().Get("ticket")
	service := r.URL.Query().Get("service")

	if stID == "" || service == "" {
		fmt.Fprintf(w, "no\n\n")
		return
	}

	t, user, err := s.validateST(stID, service)
	if err != nil || t == nil || user == "" {
		fmt.Fprintf(w, "no\n\n")
		return
	}

	fmt.Fprintf(w, "yes\n%s\n", user)
}

// serviceValidateHandler handles GET /serviceValidate (CAS 2.0/3.0).
// Returns XML response.
func (s *Server) serviceValidateHandler(w http.ResponseWriter, r *http.Request) {
	stID := r.URL.Query().Get("ticket")
	service := r.URL.Query().Get("service")

	if stID == "" {
		s.writeXMLFailure(w, "INVALID_REQUEST", "ticket parameter is missing")
		return
	}
	if service == "" {
		s.writeXMLFailure(w, "INVALID_REQUEST", "service parameter is missing")
		return
	}

	t, username, err := s.validateST(stID, service)
	if err != nil {
		s.writeXMLFailure(w, "INVALID_TICKET", err.Error())
		return
	}
	if t == nil {
		s.writeXMLFailure(w, "INVALID_TICKET", "ticket not recognized")
		return
	}

	data, err := xmlutil.ServiceValidateSuccessXML(username, nil)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/xml;charset=UTF-8")
	w.Write(data)
}

// validateST validates a service ticket and returns the ticket and username if valid.
func (s *Server) validateST(stID, service string) (*ticketRef, string, error) {
	// Check format
	if !ticket.IsValidFormat(stID, ticket.TypeST) {
		return nil, "", fmt.Errorf("invalid ticket format")
	}

	// Look up ticket
	t, err := s.store.GetTicketByTicketID(stID)
	if err != nil {
		return nil, "", fmt.Errorf("database error")
	}
	if t == nil {
		return nil, "", fmt.Errorf("ticket not found")
	}

	// Check type
	if t.TicketType != "ST" {
		return nil, "", fmt.Errorf("ticket is not a service ticket")
	}

	// Check consumed
	if t.Consumed {
		return nil, "", fmt.Errorf("ticket has already been used")
	}

	// Check expired
	if time.Now().After(t.ExpiresAt) {
		return nil, "", fmt.Errorf("ticket has expired")
	}

	// Check service URL match
	if !t.ServiceURL.Valid || t.ServiceURL.String != service {
		return nil, "", fmt.Errorf("ticket does not match service")
	}

	// Consume ticket
	if err := s.store.ConsumeTicket(stID); err != nil {
		return nil, "", fmt.Errorf("failed to consume ticket")
	}

	// Get username
	user, err := s.store.GetUserByID(t.UserID)
	if err != nil || user == nil {
		return nil, "", fmt.Errorf("user not found")
	}

	return &ticketRef{ID: t.TicketID}, user.Username, nil
}

type ticketRef struct {
	ID string
}

func (s *Server) writeXMLFailure(w http.ResponseWriter, code, msg string) {
	data, err := xmlutil.ServiceValidateFailureXML(code, msg)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml;charset=UTF-8")
	w.Write(data)
}
