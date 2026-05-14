package server

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"time"

	"github.com/soyacen/cas/internal/store"
	"github.com/soyacen/cas/internal/ticket"
)

// loginData is passed to the login template.
type loginData struct {
	Service   string
	Error     string
	CSRFToken string
	LoggedIn  bool
}

// loginHandler handles GET and POST /login.
func (s *Server) loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.loginGet(w, r)
		return
	}
	s.loginPost(w, r)
}

func (s *Server) loginGet(w http.ResponseWriter, r *http.Request) {
	service := r.URL.Query().Get("service")

	// Check for existing TGC (Ticket Granting Cookie)
	if cookie, err := r.Cookie(TGTCookieName); err == nil {
		tgt, err := s.store.GetTicketByTicketID(cookie.Value)
		if err == nil && tgt != nil && !tgt.Consumed && time.Now().Before(tgt.ExpiresAt) {
			// Valid TGT found - skip login, issue ST and redirect
			s.issueSTAndRedirect(w, r, tgt, service)
			return
		}
	}

	// No valid TGC - show login form
	csrfToken := generateCSRFToken()
	http.SetCookie(w, &http.Cookie{
		Name:     "CAS-CSRF",
		Value:    csrfToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   300, // 5 minutes
	})

	s.templates.ExecuteTemplate(w, "login.html", loginData{
		Service:   service,
		CSRFToken: csrfToken,
	})
}

func (s *Server) loginPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")
	service := r.FormValue("service")

	// Verify CSRF token
	csrfCookie, err := r.Cookie("CAS-CSRF")
	if err != nil {
		s.showLoginError(w, service, "Session expired, please try again")
		return
	}
	csrfForm := r.FormValue("csrf_token")
	if csrfCookie.Value != csrfForm {
		s.showLoginError(w, service, "Invalid request")
		return
	}

	// Authenticate user
	user, err := s.store.GetUserByUsername(username)
	if err != nil {
		s.showLoginError(w, service, "Internal error")
		return
	}
	if user == nil || !user.VerifyPassword(password) {
		s.showLoginError(w, service, "Invalid username or password")
		return
	}

	// Create TGT (Ticket Granting Ticket)
	tgtID, err := ticket.Generate(ticket.TypeTGT)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	tgt, err := s.store.CreateTicket("TGT", tgtID, user.ID, "", "", time.Now().Add(s.cfg.TGTTTL))
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Set TGC (Ticket Granting Cookie)
	http.SetCookie(w, &http.Cookie{
		Name:     TGTCookieName,
		Value:    tgt.TicketID,
		Path:     "/",
		Domain:   s.cfg.Domain,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.cfg.TGTTTL.Seconds()),
	})

	// Issue ST and redirect
	s.issueSTAndRedirect(w, r, tgt, service)
}

func (s *Server) issueSTAndRedirect(w http.ResponseWriter, r *http.Request, tgt *store.Ticket, service string) {
	if service == "" {
		// No service specified - show login success page
		s.templates.ExecuteTemplate(w, "login.html", loginData{
			Service:   "",
			Error:     "",
			CSRFToken: "",
			LoggedIn:  true,
		})
		return
	}

	// Validate service is registered (prefix match: callback URL starts with registered base URL)
	svc, err := s.store.GetServiceByURLPrefix(service)
	if err != nil || svc == nil {
		s.showLoginError(w, service, "Service not registered")
		return
	}

	// Create ST (Service Ticket)
	stID, err := ticket.Generate(ticket.TypeST)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	_, err = s.store.CreateTicket("ST", stID, tgt.UserID, service, tgt.TicketID, time.Now().Add(s.cfg.STTTL))
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Redirect to service with ticket
	u, _ := url.Parse(service)
	q := u.Query()
	q.Set("ticket", stID)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (s *Server) showLoginError(w http.ResponseWriter, service, errMsg string) {
	csrfToken := generateCSRFToken()
	http.SetCookie(w, &http.Cookie{
		Name:     "CAS-CSRF",
		Value:    csrfToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   300,
	})
	s.templates.ExecuteTemplate(w, "login.html", loginData{
		Service:   service,
		Error:     errMsg,
		CSRFToken: csrfToken,
	})
}

func generateCSRFToken() string {
	b := make([]byte, CSRFTokenLength)
	rand.Read(b)
	return hex.EncodeToString(b)
}
