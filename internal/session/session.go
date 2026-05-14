package session

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// Session represents a client-side session.
type Session struct {
	ID        string
	User      string
	ST        string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// IsExpired returns true if the session has expired.
func (s *Session) IsExpired() bool {
	return time.Now().After(s.ExpiresAt)
}

// Store is an in-memory session store with ST reverse index for SLO.
type Store struct {
	mu       sync.RWMutex
	sessions map[string]*Session // sessionID -> Session
	stIndex  map[string]string   // ST -> sessionID (for SLO lookup)
}

// NewStore creates a new session store.
func NewStore() *Store {
	return &Store{
		sessions: make(map[string]*Session),
		stIndex:  make(map[string]string),
	}
}

// Create creates a new session for the given username and ST.
func (s *Store) Create(username, st string, ttl time.Duration) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()

	id := generateSessionID()
	sess := &Session{
		ID:        id,
		User:      username,
		ST:        st,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(ttl),
	}
	s.sessions[id] = sess
	s.stIndex[st] = id
	return sess
}

// Get retrieves a session by session ID. Returns nil if not found or expired.
func (s *Store) Get(sessionID string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sess, ok := s.sessions[sessionID]
	if !ok || sess.IsExpired() {
		return nil
	}
	return sess
}

// GetByST retrieves a session by its service ticket (for SLO lookup).
func (s *Store) GetByST(st string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sessionID, ok := s.stIndex[st]
	if !ok {
		return nil
	}
	sess, ok := s.sessions[sessionID]
	if !ok {
		return nil
	}
	return sess
}

// Delete removes a session by session ID.
func (s *Store) Delete(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sess, ok := s.sessions[sessionID]
	if ok {
		delete(s.stIndex, sess.ST)
		delete(s.sessions, sessionID)
	}
}

// DeleteByST removes a session by its service ticket (used by SLO).
func (s *Store) DeleteByST(st string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sessionID, ok := s.stIndex[st]
	if !ok {
		return
	}
	delete(s.sessions, sessionID)
	delete(s.stIndex, st)
}

func generateSessionID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}
