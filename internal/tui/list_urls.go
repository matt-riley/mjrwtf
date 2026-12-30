package tui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/matt-riley/mjrwtf/internal/client"
	"github.com/matt-riley/mjrwtf/internal/tui/tui_config"
)

type viewMode int

const (
	modeBrowsing viewMode = iota
	modeFiltering
	modeCreating
	modeViewingAnalytics
	modeAnalyticsTimeRange
	modeDeleteConfirm
)

type tuiURL struct {
	ShortCode   string
	OriginalURL string
	CreatedAt   *time.Time
	ClickCount  int64
}

type listURLsMsg struct {
	requestID uint64
	offset    int
	urls      []tuiURL
	total     int
	err       error
}

func listURLsCmd(cfg tui_config.Config, limit, offset int, requestID uint64) tea.Cmd {
	return func() tea.Msg {
		base := strings.TrimSpace(cfg.BaseURL)
		if base == "" {
			return listURLsMsg{requestID: requestID, err: fmt.Errorf("base URL not set")}
		}

		c, err := client.New(base, client.WithToken(cfg.Token), client.WithTimeout(5*time.Second))
		if err != nil {
			return listURLsMsg{requestID: requestID, err: err}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		resp, err := c.ListURLs(ctx, limit, offset)
		if err != nil {
			return listURLsMsg{requestID: requestID, err: err}
		}

		out := make([]tuiURL, 0, len(resp.URLs))
		for _, u := range resp.URLs {
			created := u.CreatedAt
			out = append(out, tuiURL{
				ShortCode:   u.ShortCode,
				OriginalURL: u.OriginalURL,
				CreatedAt:   &created,
				ClickCount:  u.ClickCount,
			})
		}

		total := resp.Total
		if total == 0 {
			// If the server doesn’t return total, still behave sensibly.
			total = offset + len(out)
		}
		return listURLsMsg{requestID: requestID, offset: offset, urls: out, total: total}
	}
}

// terminalText makes untrusted text safe to render as a single terminal line.
// Terminal styling is applied only after this conversion.
func terminalText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(terminalText(s))
	runes := []rune(s)
	if max <= 0 || len(runes) <= max {
		return s
	}
	if max <= 1 {
		return string(runes[:1])
	}
	return string(runes[:max-1]) + "…"
}

func (m *model) requestListURLs(offset int) tea.Cmd {
	m.listRequest++
	return tea.Batch(m.spinner.Tick, listURLsCmd(m.cfg, m.pageSize, offset, m.listRequest))
}
