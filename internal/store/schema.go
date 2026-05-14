package store

const schemaDDL = `
CREATE TABLE IF NOT EXISTS services (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    url        TEXT    NOT NULL UNIQUE,
    name       TEXT    NOT NULL,
    slo_url    TEXT    NOT NULL,
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT    NOT NULL UNIQUE,
    password_hash TEXT    NOT NULL,
    created_at    TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS tickets (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    ticket_id        TEXT    NOT NULL UNIQUE,
    ticket_type      TEXT    NOT NULL CHECK(ticket_type IN ('TGT','ST','PGT','PT')),
    user_id          INTEGER NOT NULL REFERENCES users(id),
    service_url      TEXT,
    parent_ticket_id TEXT    REFERENCES tickets(ticket_id),
    created_at       TEXT    NOT NULL DEFAULT (datetime('now')),
    expires_at       TEXT    NOT NULL,
    consumed         INTEGER NOT NULL DEFAULT 0,
    consumed_at      TEXT
);

CREATE INDEX IF NOT EXISTS idx_tickets_ticket_id ON tickets(ticket_id);
CREATE INDEX IF NOT EXISTS idx_tickets_parent    ON tickets(parent_ticket_id);
CREATE INDEX IF NOT EXISTS idx_tickets_user_id   ON tickets(user_id);
`

func (s *Store) initSchema() error {
	_, err := s.db.Exec(schemaDDL)
	return err
}
