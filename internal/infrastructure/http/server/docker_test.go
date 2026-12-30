package server

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDockerShutdownAndStorage(t *testing.T) {
	compose, err := os.ReadFile("../../../../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	grace := regexp.MustCompile("(?m)^ +stop_grace_period: ([0-9]+)s$").FindSubmatch(compose)
	if grace == nil {
		t.Fatal("missing Compose stop grace period")
	}
	seconds, err := strconv.Atoi(string(grace[1]))
	if err != nil || time.Duration(seconds)*time.Second <= ShutdownTimeout {
		t.Fatalf("Compose stops before shutdown completes: %s", grace[1])
	}
	if _, err = exec.LookPath("make"); err != nil {
		t.Skip("make unavailable")
	}
	cmd := exec.Command("make", "-n", "docker-run", "docker-compose-up")
	cmd.Dir = "../../../.."
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--stop-timeout " + string(grace[1]), "dst=/app/data", "DATABASE_URL=/app/data/database.db", "docker compose up -d --build"} {
		if !strings.Contains(string(output), want) {
			t.Errorf("missing %s in %s", want, output)
		}
	}
}
