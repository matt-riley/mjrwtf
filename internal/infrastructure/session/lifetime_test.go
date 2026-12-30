package session

import (
	"testing"
	"time"
)

func TestSessionAbsoluteLifetime(t *testing.T) {
	store := NewStore(time.Hour)
	defer store.Shutdown()
	created, err := store.Create("user")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Refresh(created.ID); err != nil {
		t.Fatal(err)
	}
	refreshed, ok := store.Get(created.ID)
	if !ok {
		t.Fatal("expected live session")
	}
	if refreshed.ExpiresAt.After(created.CreatedAt.Add(time.Hour)) {
		t.Fatal("refresh extended session past its absolute lifetime")
	}
}

func TestRefreshCannotReviveExpiredSession(t *testing.T) {
	store := NewStore(time.Hour)
	defer store.Shutdown()
	created, err := store.Create("user")
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.sessions[created.ID].CreatedAt = time.Now().Add(-2 * time.Hour)
	store.sessions[created.ID].ExpiresAt = time.Now().Add(-time.Minute)
	store.mu.Unlock()
	if err := store.Refresh(created.ID); err == nil {
		t.Error("expected refresh of expired session to fail")
	}
	if _, ok := store.Get(created.ID); ok {
		t.Error("expired session was revived")
	}
}

func TestAbsoluteDeadlineEnforcedEvenWithLaterExpiry(t *testing.T) {
	store := NewStore(time.Hour)
	defer store.Shutdown()
	created, err := store.Create("user")
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.sessions[created.ID].CreatedAt = time.Now().Add(-2 * time.Hour)
	store.sessions[created.ID].ExpiresAt = time.Now().Add(time.Hour)
	store.mu.Unlock()
	if _, ok := store.Get(created.ID); ok {
		t.Fatal("session survived absolute deadline")
	}
	if err := store.Refresh(created.ID); err == nil {
		t.Fatal("refresh accepted session past absolute deadline")
	}
}
