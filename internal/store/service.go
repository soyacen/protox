package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Service represents a registered CAS client service.
type Service struct {
	ID        int64
	URL       string
	Name      string
	SLOURL    string
	CreatedAt time.Time
}

// CreateService registers a new CAS client service.
func (s *Store) CreateService(url, name, sloURL string) (*Service, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.Exec(
		"INSERT INTO services (url, name, slo_url, created_at) VALUES (?, ?, ?, ?)",
		url, name, sloURL, now,
	)
	if err != nil {
		return nil, fmt.Errorf("insert service: %w", err)
	}
	id, _ := result.LastInsertId()
	return &Service{ID: id, URL: url, Name: name, SLOURL: sloURL}, nil
}

// GetServiceByURL looks up a service by its base URL (exact match).
func (s *Store) GetServiceByURL(url string) (*Service, error) {
	svc := &Service{}
	var createdAt string
	err := s.db.QueryRow(
		"SELECT id, url, name, slo_url, created_at FROM services WHERE url = ?",
		url,
	).Scan(&svc.ID, &svc.URL, &svc.Name, &svc.SLOURL, &createdAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get service by url: %w", err)
	}
	svc.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return svc, nil
}

// GetServiceByURLPrefix finds a registered service whose URL is a prefix of the given URL.
// This allows callback URLs like http://www.qiandu.com:8081/cas/callback?redirect=/private
// to match a registered service http://www.qiandu.com:8081.
func (s *Store) GetServiceByURLPrefix(rawURL string) (*Service, error) {
	services, err := s.ListServices()
	if err != nil {
		return nil, err
	}
	for _, svc := range services {
		if strings.HasPrefix(rawURL, svc.URL) {
			return svc, nil
		}
	}
	return nil, nil
}

// ListServices returns all registered services.
func (s *Store) ListServices() ([]*Service, error) {
	rows, err := s.db.Query("SELECT id, url, name, slo_url, created_at FROM services")
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	defer rows.Close()

	var services []*Service
	for rows.Next() {
		svc := &Service{}
		var createdAt string
		if err := rows.Scan(&svc.ID, &svc.URL, &svc.Name, &svc.SLOURL, &createdAt); err != nil {
			return nil, fmt.Errorf("scan service: %w", err)
		}
		svc.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		services = append(services, svc)
	}
	return services, nil
}
