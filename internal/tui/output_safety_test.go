package tui

import (
	"strings"
	"testing"
	"unicode"

	"github.com/matt-riley/mjrwtf/internal/client"
	"github.com/matt-riley/mjrwtf/internal/tui/tui_config"
)

func TestServerTextCannotControlTerminal(t *testing.T) {
	// Include line breaks, escape sequences, DEL and both ends of C1.
	unsafe := "東京\x00\x07\n\r\t\x1b[2J\x7f\u0085\u009b31m café"
	check := func(t *testing.T, output string) {
		t.Helper()
		for _, bad := range []string{"\x00", "\x07", "\r", "\t", "\x1b[2J", "\x7f", "\u0085", "\u009b"} {
			if strings.Contains(output, bad) {
				t.Errorf("terminal output contains %q: %q", bad, output)
			}
		}
		if !strings.Contains(output, "東京") || !strings.Contains(output, "café") {
			t.Errorf("international text lost: %q", output)
		}
	}
	t.Run("list", func(t *testing.T) {
		m := newModel(tui_config.Config{}, nil)
		m.loading = false
		m.filtered = []tuiURL{{ShortCode: unsafe, OriginalURL: unsafe}}
		check(t, m.View().Content)
	})
	t.Run("analytics", func(t *testing.T) {
		m := newModel(tui_config.Config{}, nil)
		m.mode = modeViewingAnalytics
		m.analytics = &client.GetAnalyticsResponse{ShortCode: unsafe, OriginalURL: unsafe, ByCountry: map[string]int64{unsafe: 1}, ByReferrer: map[string]int64{unsafe: 1}, ByDate: map[string]int64{unsafe: 1}}
		check(t, strings.Join(m.analyticsLines(), "\n"))
	})
	t.Run("delete", func(t *testing.T) {
		m := newModel(tui_config.Config{}, nil)
		m.mode = modeDeleteConfirm
		m.deleteConfirmShortCode, m.deleteConfirmOriginalURL = unsafe, unsafe
		check(t, m.View().Content)
	})
	t.Run("errors", func(t *testing.T) {
		m := newModel(tui_config.Config{}, nil)
		m.loading = false
		m.initialListError, m.status = unsafe, unsafe
		check(t, m.View().Content)
	})
}

func TestTruncatePreservesUTF8(t *testing.T) {
	got := truncate("東京é世界", 4)
	if !utf8ValidWithoutControls(got) || got != "東京é…" {
		t.Fatalf("truncate = %q", got)
	}
}

func TestTerminalTextRemovesAllControls(t *testing.T) {
	var input strings.Builder
	input.WriteString("東京")
	for r := rune(0); r <= 0x9f; r++ {
		if unicode.IsControl(r) {
			input.WriteRune(r)
		}
	}
	input.WriteString(" café")
	got := terminalText(input.String())
	for _, r := range got {
		if unicode.IsControl(r) {
			t.Fatalf("control %U survived sanitization", r)
		}
	}
	if !strings.HasPrefix(got, "東京") || !strings.HasSuffix(got, " café") {
		t.Fatalf("international text lost: %q", got)
	}
}

func utf8ValidWithoutControls(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) || r == '\uFFFD' {
			return false
		}
	}
	return true
}
