package store

import (
	"database/sql"
	"fmt"
	"time"
)

// Ticket represents a CAS ticket record (TGT, ST, PGT, or PT).
type Ticket struct {
	ID             int64
	TicketID       string
	TicketType     string
	UserID         int64
	ServiceURL     sql.NullString
	ParentTicketID sql.NullString
	CreatedAt      time.Time
	ExpiresAt      time.Time
	Consumed       bool
	ConsumedAt     sql.NullTime
}

// CreateTicket inserts a new ticket into the database.
func (s *Store) CreateTicket(ticketType, ticketID string, userID int64, serviceURL, parentTicketID string, expiresAt time.Time) (*Ticket, error) {
	now := time.Now().UTC()

	svc := sql.NullString{String: serviceURL, Valid: serviceURL != ""}
	parent := sql.NullString{String: parentTicketID, Valid: parentTicketID != ""}

	result, err := s.db.Exec(
		`INSERT INTO tickets (ticket_id, ticket_type, user_id, service_url, parent_ticket_id, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ticketID, ticketType, userID, svc, parent,
		now.UTC().Format(time.RFC3339), expiresAt.UTC().Format(time.RFC3339),
	)
	if err != nil {
		return nil, fmt.Errorf("insert ticket: %w", err)
	}

	id, _ := result.LastInsertId()
	return &Ticket{
		ID:             id,
		TicketID:       ticketID,
		TicketType:     ticketType,
		UserID:         userID,
		ServiceURL:     svc,
		ParentTicketID: parent,
		CreatedAt:      now,
		ExpiresAt:      expiresAt,
		Consumed:       false,
	}, nil
}

// GetTicketByTicketID looks up a ticket by its ticket ID string.
func (s *Store) GetTicketByTicketID(ticketID string) (*Ticket, error) {
	t := &Ticket{}
	var createdAt, expiresAt string
	var consumed int

	var consumedAtStr string
	err := s.db.QueryRow(
		`SELECT id, ticket_id, ticket_type, user_id, service_url, parent_ticket_id, created_at, expires_at, consumed, consumed_at
		 FROM tickets WHERE ticket_id = ?`,
		ticketID,
	).Scan(&t.ID, &t.TicketID, &t.TicketType, &t.UserID, &t.ServiceURL, &t.ParentTicketID, &createdAt, &expiresAt, &consumed, &consumedAtStr)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get ticket: %w", err)
	}

	t.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	t.ExpiresAt, _ = time.Parse(time.RFC3339, expiresAt)
	t.Consumed = consumed == 1
	if consumedAtStr != "" {
		if ct, err := time.Parse(time.RFC3339, consumedAtStr); err == nil {
			t.ConsumedAt = sql.NullTime{Time: ct, Valid: true}
		}
	}
	return t, nil
}

// ConsumeTicket marks a ticket as used (consumed=1).
func (s *Store) ConsumeTicket(ticketID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.Exec(
		"UPDATE tickets SET consumed = 1, consumed_at = ? WHERE ticket_id = ? AND consumed = 0",
		now, ticketID,
	)
	if err != nil {
		return fmt.Errorf("consume ticket: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return fmt.Errorf("ticket already consumed or not found: %s", ticketID)
	}
	return nil
}

// DeleteTicket removes a ticket from the database.
func (s *Store) DeleteTicket(ticketID string) error {
	_, err := s.db.Exec("DELETE FROM tickets WHERE ticket_id = ?", ticketID)
	if err != nil {
		return fmt.Errorf("delete ticket: %w", err)
	}
	return nil
}

// GetSTsByParentTGT returns all service tickets whose parent is the given TGT.
func (s *Store) GetSTsByParentTGT(tgtTicketID string) ([]*Ticket, error) {
	rows, err := s.db.Query(
		`SELECT id, ticket_id, ticket_type, user_id, service_url, parent_ticket_id, created_at, expires_at, consumed, consumed_at
		 FROM tickets WHERE parent_ticket_id = ?`,
		tgtTicketID,
	)
	if err != nil {
		return nil, fmt.Errorf("get STs by parent TGT: %w", err)
	}
	defer rows.Close()

	var tickets []*Ticket
	for rows.Next() {
		t := &Ticket{}
		var createdAt, expiresAt, consumedAtStr string
		var consumed int
		if err := rows.Scan(&t.ID, &t.TicketID, &t.TicketType, &t.UserID, &t.ServiceURL, &t.ParentTicketID, &createdAt, &expiresAt, &consumed, &consumedAtStr); err != nil {
			return nil, fmt.Errorf("scan ticket: %w", err)
		}
		t.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		t.ExpiresAt, _ = time.Parse(time.RFC3339, expiresAt)
		t.Consumed = consumed == 1
		if consumedAtStr != "" {
			if ct, err := time.Parse(time.RFC3339, consumedAtStr); err == nil {
				t.ConsumedAt = sql.NullTime{Time: ct, Valid: true}
			}
		}
		tickets = append(tickets, t)
	}
	return tickets, nil
}

// CleanExpiredTickets deletes tickets that have expired.
func (s *Store) CleanExpiredTickets() error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec("DELETE FROM tickets WHERE expires_at < ?", now)
	if err != nil {
		return fmt.Errorf("clean expired tickets: %w", err)
	}
	return nil
}
