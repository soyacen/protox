package server

import (
	"net/http"

	"github.com/soyacen/cas/internal/xmlutil"
)

// proxyHandler handles GET /proxy (CAS proxy ticket issuance).
func (s *Server) proxyHandler(w http.ResponseWriter, r *http.Request) {
	pgt := r.URL.Query().Get("pgt")
	targetService := r.URL.Query().Get("targetService")

	if pgt == "" {
		s.writeProxyFailure(w, "INVALID_REQUEST", "pgt parameter is missing")
		return
	}
	if targetService == "" {
		s.writeProxyFailure(w, "INVALID_REQUEST", "targetService parameter is missing")
		return
	}

	// Proxy support is a lower-priority feature
	s.writeProxyFailure(w, "UNAUTHORIZED_SERVICE", "proxy service not implemented")
}

// proxyValidateHandler handles GET /proxyValidate (CAS 3.0).
func (s *Server) proxyValidateHandler(w http.ResponseWriter, r *http.Request) {
	// For now, proxyValidate works the same as serviceValidate
	s.serviceValidateHandler(w, r)
}

func (s *Server) writeProxyFailure(w http.ResponseWriter, code, msg string) {
	data, err := xmlutil.ProxyFailureXML(code, msg)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml;charset=UTF-8")
	w.Write(data)
}
