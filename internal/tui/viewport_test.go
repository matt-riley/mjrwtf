package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/matt-riley/mjrwtf/internal/client"
	"github.com/matt-riley/mjrwtf/internal/tui/tui_config"
)

func TestViewsFit(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 120, Height: 30}, {Width: 100, Height: 16}, {Width: 100, Height: 24}, {Width: 100, Height: 40}, {Width: 59, Height: 24}, {Width: 80, Height: 11}, {Width: 30, Height: 6}, {Width: 20, Height: 1}} {
		m := newModel(tui_config.Config{BaseURL: "https://example.com/" + strings.Repeat("東京", 80)}, nil)
		next, _ := m.Update(size)
		m = requireModel(t, next)
		m.loading = false
		m.status = "Error: 401"
		for i := range 20 {
			m.filtered = append(m.filtered, tuiURL{ShortCode: fmt.Sprintf("code%02d", i), OriginalURL: strings.Repeat("東京", 80)})
		}
		m.cursor = 19
		m.filterQuery = "nomatchyet"
		m.deleteConfirmOriginalURL = m.filtered[0].OriginalURL
		_ = m.createInput.Focus()
		_ = m.analyticsStartInput.Focus()
		m.analytics = &client.GetAnalyticsResponse{ByDate: map[string]int64{}}
		for i := range 60 {
			m.analytics.ByDate[fmt.Sprintf("2026-%02d", i)] = 1
		}
		check := func(state string) string {
			t.Helper()
			view := m.View().Content
			if lipgloss.Width(view) > size.Width || lipgloss.Height(view) > size.Height {
				t.Fatalf("%v mode %v %s renders %dx%d", size, m.mode, state, lipgloss.Width(view), lipgloss.Height(view))
			}
			return ansi.Strip(view)
		}
		for mode := modeBrowsing; mode <= modeDeleteConfirm; mode++ {
			m.mode = mode
			view := check("loaded")
			if mode == modeBrowsing && (!strings.Contains(view, "code19") || size.Height >= 3 && !strings.Contains(view, "401")) {
				t.Fatal(view)
			}
			if mode == modeBrowsing && size.Width == 59 && !strings.Contains(view, "code18") {
				t.Fatal(view)
			}
			if mode == modeFiltering && size.Height >= 3 && (!strings.Contains(view, "nomatchyet") || !strings.Contains(view, "apply")) {
				t.Fatal(view)
			}
			if mode == modeViewingAnalytics && size.Height >= 16 && (!strings.Contains(view, "Scroll:") || !strings.Contains(view, "401")) {
				t.Fatal(view)
			}
			m.loading, m.analyticsLoading, m.createLoading, m.deleteLoading = true, true, true, true
			check("loading")
			m.loading, m.analyticsLoading, m.createLoading, m.deleteLoading = false, false, false, false
		}
		m.mode = modeBrowsing
		m.filtered = nil
		check("empty")
		m.initialListError = strings.Repeat("東京", 80)
		check("failed")
	}
}

func TestFilterUnicodeAndPaste(t *testing.T) {
	m := newModel(tui_config.Config{}, nil)
	for _, msg := range []tea.Msg{tea.KeyPressMsg{Code: '/'}, tea.KeyPressMsg{Code: 'ü', Text: "ü"}, tea.KeyPressMsg{Code: tea.KeySpace}, tea.PasteMsg{Content: "東京e\u0301"}, tea.KeyPressMsg{Code: tea.KeyBackspace}} {
		next, _ := m.Update(msg)
		m = requireModel(t, next)
	}
	if m.filterQuery != "ü 東京" {
		t.Fatal(m.filterQuery)
	}
	for width := range 20 {
		got := truncate("https://例え.jp/東京", width)
		if !utf8.ValidString(got) || lipgloss.Width(got) > width {
			t.Fatalf("%d: %q", width, got)
		}
	}
}

func TestCreateLongURL(t *testing.T) {
	for _, length := range []int{2048, 2049, 3026} {
		for _, paste := range []bool{false, true} {
			const prefix = "https://example.com/?q="
			original := prefix + strings.Repeat("x", length-len(prefix))
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body client.CreateURLRequest
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.OriginalURL != original {
					t.Errorf("submitted %d characters, expected %d", len(body.OriginalURL), length)
				}
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte("{}"))
			}))
			t.Cleanup(server.Close)
			m := newModel(tui_config.Config{BaseURL: server.URL}, nil)
			next, _ := m.Update(tea.KeyPressMsg{Code: 'c'})
			m = requireModel(t, next)
			if paste {
				next, _ = m.Update(tea.PasteMsg{Content: original})
			} else {
				for _, key := range original {
					next, _ = m.Update(tea.KeyPressMsg{Code: key, Text: string(key)})
					m = requireModel(t, next)
				}
			}
			m = requireModel(t, next)
			_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			if cmd == nil {
				t.Fatal("missing submission")
			}
			batch, ok := cmd().(tea.BatchMsg)
			if !ok {
				t.Fatal("missing batch")
			}
			if result := requireCreateURLMsg(t, batch[1]()); result.err != nil {
				t.Fatal(result.err)
			}
		}
	}
}

func TestActionStatusSurvivesReload(t *testing.T) {
	old := clipboardWriteAll
	t.Cleanup(func() { clipboardWriteAll = old })
	clipboardWriteAll = func(string) error { return errors.New("no clipboard") }
	for _, msg := range []tea.Msg{nil, createURLMsg{resp: &client.CreateURLResponse{ShortURL: "https://sho.rt/new1"}}, deleteURLMsg{shortCode: "abc"}} {
		m := newModel(tui_config.Config{}, []string{"config warning"})
		if msg != nil {
			m.total = 2
			next, _ := m.Update(msg)
			m = requireModel(t, next)
		}
		want := m.status
		next, _ := m.Update(listURLsMsg{requestID: m.listRequest, total: 1, urls: []tuiURL{{ShortCode: "new1"}}})
		m = requireModel(t, next)
		if m.status != want || !strings.Contains(ansi.Strip(m.View().Content), want) {
			t.Fatal(m.status)
		}
		next, _ = m.Update(tea.KeyPressMsg{Code: 'j'})
		m = requireModel(t, next)
		if m.status == want {
			t.Fatal("status retained")
		}
		next, _ = m.Update(tea.KeyPressMsg{Code: 'r'})
		m = requireModel(t, next)
		next, _ = m.Update(listURLsMsg{requestID: m.listRequest, total: 1, urls: []tuiURL{{ShortCode: "new1"}}})
		if requireModel(t, next).status != "Loaded 1/1" {
			t.Fatal(next)
		}
	}
}

func TestRecentDates(t *testing.T) {
	for _, count := range []int{60, 61, 100} {
		dates := map[string]int64{}
		start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		day := func(i int) string { return start.AddDate(0, 0, i).Format(time.DateOnly) }
		for i := range count {
			dates[day(i)] = 1
		}
		view := ansi.Strip(strings.Join(formatDateMapSection("By date", dates, 60), "\n"))
		for i := range count {
			if strings.Contains(view, day(i)) != (i >= count-60) {
				t.Fatal(day(i))
			}
		}
		if count > 60 && !strings.Contains(view, fmt.Sprintf("%d older dates omitted", count-60)) {
			t.Fatal(view)
		}
	}
}
