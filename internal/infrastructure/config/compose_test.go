package config

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// Render an isolated project so developer credentials cannot affect the test.
func composeConfig(t *testing.T, settings string) (*Config, error) {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("Docker Compose unavailable")
	}
	dir := t.TempDir()
	data, err := os.ReadFile("../../../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	if writeErr := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), data, 0600); writeErr != nil {
		t.Fatal(writeErr)
	}
	if settings != "" {
		if writeErr := os.WriteFile(filepath.Join(dir, ".env"), []byte(settings), 0600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	cmd := exec.Command("docker", "compose", "config", "--format", "json")
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var project struct {
		Services map[string]struct{ Environment map[string]*string }
	}
	if err := json.Unmarshal(raw, &project); err != nil {
		t.Fatal(err)
	}
	for key, value := range project.Services["mjrwtf"].Environment {
		if value == nil {
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		} else {
			t.Setenv(key, *value)
		}
	}
	return LoadConfig()
}

func TestComposeCredentials(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		tokens         []string
	}{
		{"legacy", "AUTH_TOKEN=legacy", []string{"legacy"}},
		{"plural", "AUTH_TOKENS=one,two", []string{"one", "two"}},
		{"both", "AUTH_TOKEN=legacy\nAUTH_TOKENS=one", []string{"one"}},
		{"empty", "AUTH_TOKEN=legacy\nAUTH_TOKENS=", nil},
		{"missing", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := composeConfig(t, tc.settings)
			if tc.tokens == nil {
				if !errors.Is(err, ErrMissingAuthToken) {
					t.Fatal("expected missing credentials")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := cfg.Validate(); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(cfg.AuthTokens, tc.tokens) {
				t.Fatal("unexpected active credentials")
			}
		})
	}
}

func TestComposeTuning(t *testing.T) {
	for _, tc := range []struct {
		settings       string
		workers, queue int
		timeout, poll  string
	}{
		{"", 100, 200, "5s", "5m0s"},
		{"REDIRECT_CLICK_WORKERS=2", 2, 4, "5s", "5m0s"},
		{"DB_TIMEOUT=1s\nREDIRECT_CLICK_WORKERS=2\nREDIRECT_CLICK_QUEUE_SIZE=8\nURL_STATUS_CHECKER_POLL_INTERVAL=3m", 2, 8, "1s", "3m0s"},
	} {
		cfg, err := composeConfig(t, "AUTH_TOKEN=test\n"+tc.settings)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.RedirectClickWorkers != tc.workers || cfg.RedirectClickQueueSize != tc.queue || cfg.DBTimeout.String() != tc.timeout || cfg.URLStatusCheckerPollInterval.String() != tc.poll {
			t.Errorf("unexpected tuning for %q", tc.settings)
		}
	}
}
