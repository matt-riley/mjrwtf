package config

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestLoadConfigRejectsExampleToken(t *testing.T) {
	for _, tc := range []struct {
		name, legacy, plural string
		pluralSet, rejected  bool
	}{
		{"legacy", "your-secret-auth-token-here", "", false, true},
		{"legacy whitespace", "  your-secret-auth-token-here  ", "", false, true},
		{"plural", "ignored", "real-token, your-secret-auth-token-here", true, true},
		{"ignored legacy", "your-secret-auth-token-here", "real-token", true, false},
		{"valid legacy", "real-token", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "test.db")
			t.Setenv("AUTH_TOKEN", tc.legacy)
			t.Setenv("AUTH_TOKENS", tc.plural)
			if !tc.pluralSet {
				if err := os.Unsetenv("AUTH_TOKENS"); err != nil {
					t.Fatal(err)
				}
			}
			_, err := LoadConfig()
			if tc.rejected {
				if !errors.Is(err, ErrExampleAuthToken) {
					t.Fatalf("expected example-token error, got %v", err)
				}
				if strings.Contains(err.Error(), "your-secret-auth-token-here") {
					t.Fatal("error exposes token")
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestArchiveLookupOptIn(t *testing.T) {
	t.Setenv("DATABASE_URL", "test.db")
	t.Setenv("AUTH_TOKENS", "test-token")
	t.Setenv("URL_STATUS_CHECKER_ARCHIVE_LOOKUP_ENABLED", "false")
	if err := os.Unsetenv("URL_STATUS_CHECKER_ARCHIVE_LOOKUP_ENABLED"); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URLStatusCheckerArchiveLookupEnabled {
		t.Fatal("archive lookup must default to disabled")
	}
	t.Setenv("URL_STATUS_CHECKER_ARCHIVE_LOOKUP_ENABLED", "true")
	cfg, err = LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.URLStatusCheckerArchiveLookupEnabled {
		t.Fatal("explicit archive lookup should be enabled")
	}
}
