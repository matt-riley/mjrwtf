package session

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"sync"
	"time"
)

const (
	// CleanupInterval is how often expired sessions are removed from the store
	CleanupInterval = 1 * time.Hour
)

// ErrSessionNotFound indicates that a session is missing or expired.
var ErrSessionNotFound = errors.New("session not found or expired")

// Session represents a user session
type Session struct {
	ID        string
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Store manages user sessions
type Store struct {
	sessions map[string]*Session
	mu       sync.RWMutex
	ttl      time.Duration
	done     chan struct{}
	once     sync.Once
}

// NewStore creates a session store with an absolute lifetime of ttl.
func NewStore(ttl time.Duration) *Store {
	store := &Store{
		sessions: make(map[string]*Session),
		ttl:      ttl,
		done:     make(chan struct{}),
	}

	// Start background cleanup goroutine
	go store.cleanup()

	return store
}

// Create creates a new session for the given user ID
func (s *Store) Create(userID string) (*Session, error) {
	sessionID, err := generateSessionID()
	if err != nil {
		return nil, err
	}

	now := time.Now()
	session := &Session{
		ID:        sessionID,
		UserID:    userID,
		CreatedAt: now,
		ExpiresAt: now.Add(s.ttl),
	}

	s.mu.Lock()
	s.sessions[sessionID] = session
	s.mu.Unlock()

	// Return a copy to prevent external modifications
	sessionCopy := *session
	return &sessionCopy, nil
}

// Get retrieves a session by ID
func (s *Store) Get(sessionID string) (*Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	session, exists := s.sessions[sessionID]
	if !exists {
		return nil, false
	}

	// Check if session is expired
	if s.expired(session, time.Now()) {
		return nil, false
	}

	// Return a copy to prevent external modifications
	sessionCopy := *session
	return &sessionCopy, true
}

// Delete removes a session by ID
func (s *Store) Delete(sessionID string) {
	s.mu.Lock()
	delete(s.sessions, sessionID)
	s.mu.Unlock()
}

// Refresh extends the expiration time up to the session's absolute deadline.
func (s *Store) Refresh(sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, exists := s.sessions[sessionID]
	if !exists {
		return ErrSessionNotFound
	}

	now := time.Now()
	if s.expired(session, now) {
		delete(s.sessions, sessionID)
		return ErrSessionNotFound
	}
	session.ExpiresAt = session.CreatedAt.Add(s.ttl)
	return nil
}

func (s *Store) expired(session *Session, now time.Time) bool {
	return !now.Before(session.ExpiresAt) || !now.Before(session.CreatedAt.Add(s.ttl))
}

// cleanup removes expired sessions periodically
func (s *Store) cleanup() {
	ticker := time.NewTicker(CleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.mu.Lock()
			now := time.Now()
			for id, session := range s.sessions {
				if s.expired(session, now) {
					delete(s.sessions, id)
				}
			}
			s.mu.Unlock()
		case <-s.done:
			return
		}
	}
}

// Shutdown stops the cleanup goroutine
func (s *Store) Shutdown() {
	s.once.Do(func() {
		close(s.done)
	})
}

// generateSessionID generates a cryptographically secure random session ID
func generateSessionID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}
