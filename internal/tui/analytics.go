package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/matt-riley/mjrwtf/internal/client"
	"github.com/matt-riley/mjrwtf/internal/tui/tui_config"
)

type getAnalyticsMsg struct {
	requestID uint64
	resp      *client.GetAnalyticsResponse
	err       error
}

func getAnalyticsCmd(cfg tui_config.Config, shortCode string, startTime, endTime *time.Time, requestID uint64) tea.Cmd {
	return func() tea.Msg {
		base := strings.TrimSpace(cfg.BaseURL)
		if base == "" {
			return getAnalyticsMsg{requestID: requestID, err: fmt.Errorf("base URL not set")}
		}

		c, err := client.New(base, client.WithToken(cfg.Token), client.WithTimeout(5*time.Second))
		if err != nil {
			return getAnalyticsMsg{requestID: requestID, err: err}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()

		resp, err := c.GetAnalytics(ctx, shortCode, startTime, endTime)
		if err != nil {
			return getAnalyticsMsg{requestID: requestID, err: err}
		}
		return getAnalyticsMsg{requestID: requestID, resp: resp}
	}
}

func (m *model) requestGetAnalytics() tea.Cmd {
	m.analyticsRequest++
	return tea.Batch(m.spinner.Tick, getAnalyticsCmd(m.cfg, m.analyticsShortCode, m.analyticsStartTime, m.analyticsEndTime, m.analyticsRequest))
}
