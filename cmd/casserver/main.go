package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/soyacen/cas/internal/server"
)

func main() {
	addr := flag.String("addr", ":8443", "listen address")
	domain := flag.String("domain", "cas.qiandu.com", "CAS server domain")
	dbPath := flag.String("db", "./data/cas.db", "SQLite database path")
	flag.Parse()
	log.SetFlags(log.Lshortfile | log.LstdFlags)

	cfg := server.DefaultConfig()
	cfg.Addr = *addr
	cfg.Domain = *domain
	cfg.DBPath = *dbPath

	srv, err := server.New(cfg)
	if err != nil {
		log.Fatalf("create CAS server: %v", err)
	}

	// Seed demo data
	seedData(srv)

	// Graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("Shutting down CAS server...")
		srv.Store().Close()
		os.Exit(0)
	}()

	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("CAS server error: %v", err)
	}
}

func seedData(srv *server.Server) {
	store := srv.Store()

	// Create demo users
	if u, err := store.CreateUser("admin", "admin123"); err != nil {
		log.Printf("seed user admin: %v", err)
	} else {
		log.Printf("Created user: %s (id=%d)", u.Username, u.ID)
	}

	if u, err := store.CreateUser("zhangsan", "123456"); err != nil {
		log.Printf("seed user zhangsan: %v", err)
	} else {
		log.Printf("Created user: %s (id=%d)", u.Username, u.ID)
	}

	// Register services
	if svc, err := store.CreateService(
		"http://www.qiandu.com:8081",
		"WWW Service",
		"http://www.qiandu.com:8081/cas/slo",
	); err != nil {
		log.Printf("seed service www: %v", err)
	} else {
		log.Printf("Registered service: %s (%s)", svc.Name, svc.URL)
	}

	if svc, err := store.CreateService(
		"http://mail.qiandu.com:8082",
		"Mail Service",
		"http://mail.qiandu.com:8082/cas/slo",
	); err != nil {
		log.Printf("seed service mail: %v", err)
	} else {
		log.Printf("Registered service: %s (%s)", svc.Name, svc.URL)
	}
}
