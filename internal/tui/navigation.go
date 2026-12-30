package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m *model) cursorDown() {
	if len(m.filtered) == 0 {
		m.cursor = 0
		return
	}
	if m.cursor < len(m.filtered)-1 {
		m.cursor++
	}
}

func (m *model) cursorUp() {
	if len(m.filtered) == 0 {
		m.cursor = 0
		return
	}
	if m.cursor > 0 {
		m.cursor--
	}
}

func (m model) nextPage() (tea.Model, tea.Cmd) {
	if m.loading {
		return m, nil
	}
	if len(m.urls) == 0 {
		return m, nil
	}
	if m.offset+len(m.urls) >= m.total {
		m.status = "Already on last page"
		return m, nil
	}
	m.loading = true
	m.status = "Loading next page..."
	return m, m.requestListURLs(m.offset + len(m.urls))
}

func (m model) prevPage() (tea.Model, tea.Cmd) {
	if m.loading {
		return m, nil
	}
	if m.offset <= 0 {
		m.status = "Already on first page"
		return m, nil
	}
	m.loading = true
	m.status = "Loading previous page..."
	return m, m.requestListURLs(max(0, m.offset-m.pageSize))
}

func (m *model) startFilter() {
	m.mode = modeFiltering
	m.filterQuery = ""
}

func (m *model) cancelFilter() {
	m.mode = modeBrowsing
	m.filterQuery = ""
	m.applyFilter()
	m.status = "Filter cleared"
}

func (m *model) filterInput(k tea.KeyPressMsg) {
	switch k.String() {
	case "backspace":
		// Delete the last grapheme, including any combining marks.
		for tail := m.filterQuery; tail != ""; {
			cluster, _ := ansi.FirstGraphemeCluster(tail, ansi.GraphemeWidth)
			if len(cluster) == len(tail) {
				m.filterQuery = m.filterQuery[:len(m.filterQuery)-len(tail)]
				break
			}
			tail = tail[len(cluster):]
		}
	case "space":
		m.filterQuery += " "
	default:
		m.filterQuery += k.Text
	}
}

func (m *model) applyFilter() {
	m.appliedQuery = m.filterQuery
	m.mode = modeBrowsing
	m.cursor = 0
	m.refreshFilteredURLs()
}

func (m *model) refreshFilteredURLs() {
	q := strings.ToLower(strings.TrimSpace(m.appliedQuery))
	filtered := make([]tuiURL, 0, len(m.urls))
	for _, u := range m.urls {
		if strings.Contains(strings.ToLower(u.ShortCode), q) || strings.Contains(strings.ToLower(u.OriginalURL), q) {
			filtered = append(filtered, u)
		}
	}
	m.filtered = filtered
	if m.cursor >= len(filtered) {
		m.cursor = max(0, len(filtered)-1)
	}
}
