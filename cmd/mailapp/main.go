package main

import (
	"flag"
	"html/template"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/soyacen/cas/internal/client"
)

func main() {
	addr := flag.String("addr", ":8082", "listen address")
	casURL := flag.String("cas-url", "http://cas.qiandu.com:8443", "CAS server URL")
	serviceURL := flag.String("service-url", "http://mail.qiandu.com:8082", "this service's URL")
	flag.Parse()

	cfg := &client.Config{
		CASServerURL: *casURL,
		ServiceURL:   *serviceURL,
	}

	c := client.New(cfg)

	tmpl := template.Must(template.ParseGlob("templates/mailapp/*.html"))

	mux := http.NewServeMux()

	// Public page
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		tmpl.ExecuteTemplate(w, "index.html", nil)
	})

	// Protected page
	mux.Handle("/private", c.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username := client.GetUsername(r)
		tmpl.ExecuteTemplate(w, "private.html", map[string]string{
			"Username":   username,
			"CASServer":  cfg.CASServerURL,
			"WWWService": "http://www.qiandu.com:8081",
		})
	})))

	// CAS callback
	mux.Handle("/cas/callback", c.CallbackHandler())

	// SLO endpoint
	mux.Handle("/cas/slo", c.SLOHandler())

	// Local logout
	mux.HandleFunc("/logout", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(client.SessionCookieName)
		if err == nil {
			c.Sessions().Delete(cookie.Value)
		}
		http.SetCookie(w, &http.Cookie{
			Name:   client.SessionCookieName,
			Value:  "",
			Path:   "/",
			MaxAge: -1,
		})
		http.Redirect(w, r, cfg.CASServerURL+"/logout", http.StatusFound)
	})

	// Graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("Shutting down mailapp...")
		os.Exit(0)
	}()

	log.Printf("Mail app listening on %s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatalf("mailapp error: %v", err)
	}
}
