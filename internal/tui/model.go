package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"
	"github.com/matt-riley/mjrwtf/internal/client"
	"github.com/matt-riley/mjrwtf/internal/tui/styles"
	"github.com/matt-riley/mjrwtf/internal/tui/tui_config"
)

var clipboardWriteAll = clipboard.WriteAll
var clipboardReadAll = clipboard.ReadAll

const (
	maxCreateInputWidth = 100

	maxAnalyticsInputWidth = 40

	defaultTableURLWidth = 80
	tableURLWidthMargin  = 60
	minTableURLWidth     = 20
	maxTableURLWidth     = 120

	maxDetailURLWidth    = 120
	detailURLWidthMargin = 20
	minDetailURLWidth    = 30
)

type clipboardResult struct {
	session uint64
	content string
	err     error
}

type model struct {
	editorSession uint64
	cfg           tui_config.Config
	warnings      []string

	spinner          spinner.Model
	loading          bool
	listRequest      uint64
	listLoaded       bool
	initialListError string
	status           string
	preserveStatus   bool

	createInput   textinput.Model
	createLoading bool

	deleteLoading            bool
	deleteConfirmShortCode   string
	deleteConfirmOriginalURL string

	mode viewMode

	urls         []tuiURL
	filtered     []tuiURL
	cursor       int
	filterQuery  string
	appliedQuery string
	total        int

	// Analytics view state
	analyticsLoading   bool
	analyticsRequest   uint64
	analytics          *client.GetAnalyticsResponse
	analyticsShortCode string
	analyticsScroll    int

	analyticsStartInput textinput.Model
	analyticsEndInput   textinput.Model
	analyticsRangeFocus int // 0=start, 1=end

	analyticsStartTime *time.Time
	analyticsEndTime   *time.Time

	width  int
	height int

	pageSize int
	offset   int
}

func newModel(cfg tui_config.Config, warnings []string) model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(styles.Mauve)

	create := textinput.New()
	create.Placeholder = "https://example.com"
	create.SetWidth(80)

	start := textinput.New()
	start.Placeholder = "2025-11-20T00:00:00Z"
	start.CharLimit = 64
	start.SetWidth(32)

	end := textinput.New()
	end.Placeholder = "2025-11-22T23:59:59Z"
	end.CharLimit = 64
	end.SetWidth(32)

	m := model{
		cfg:      cfg,
		warnings: warnings,
		spinner:  sp,
		loading:  true,
		status:   "Starting...",
		mode:     modeBrowsing,
		filtered: []tuiURL{},
		pageSize: 20,
		offset:   0,

		createInput: create,

		analyticsStartInput: start,
		analyticsEndInput:   end,
	}
	if len(warnings) > 0 {
		m.status = warnings[0]
		m.preserveStatus = true
	}
	return m
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, listURLsCmd(m.cfg, m.pageSize, m.offset, m.listRequest))
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width > 0 {
			chrome := styles.PanelStyle.GetHorizontalFrameSize() + styles.InputBoxStyle.GetHorizontalFrameSize() + lipgloss.Width(m.createInput.Prompt) + 1
			w := max(1, m.width-chrome)
			m.createInput.SetWidth(min(w, maxCreateInputWidth))
			tw := min(w, maxAnalyticsInputWidth)
			m.analyticsStartInput.SetWidth(tw)
			m.analyticsEndInput.SetWidth(tw)
		}
		return m, nil
	case tea.PasteMsg:
		if m.mode == modeFiltering {
			m.filterQuery += terminalText(msg.Content)
			return m, nil
		}
		return m.updateEditor(msg)
	case tea.KeyPressMsg:
		if m.preserveStatus {
			m.preserveStatus = false
			m.status = ""
		}
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "q":
			if m.mode == modeCreating || m.mode == modeFiltering || m.mode == modeAnalyticsTimeRange {
				break
			}
			return m, tea.Quit
		}

		switch m.mode {
		case modeCreating:
			if m.createLoading {
				return m, nil
			}
			switch msg.String() {
			case "esc":
				m.mode = modeBrowsing
				m.createInput.SetValue("")
				m.createInput.Blur()
				m.status = "Create cancelled"
				return m, nil
			case "enter":
				original := strings.TrimSpace(m.createInput.Value())
				if err := validateHTTPURL(original); err != nil {
					m.status = "Error: " + err.Error()
					return m, nil
				}
				m.createLoading = true
				m.status = "Creating..."
				return m, tea.Batch(m.spinner.Tick, createURLCmd(m.cfg, original))
			default:
				return m.updateEditor(msg)
			}

		case modeAnalyticsTimeRange:
			switch msg.String() {
			case "esc":
				m.mode = modeViewingAnalytics
				m.status = "Time range cancelled"
				return m, nil
			case "tab":
				m.editorSession++
				if m.analyticsRangeFocus == 0 {
					m.analyticsRangeFocus = 1
					m.analyticsStartInput.Blur()
					cmd := m.analyticsEndInput.Focus()
					return m, cmd
				}
				m.analyticsRangeFocus = 0
				m.analyticsEndInput.Blur()
				cmd := m.analyticsStartInput.Focus()
				return m, cmd
			case "enter":
				if m.analyticsRangeFocus == 0 {
					m.editorSession++
					m.analyticsRangeFocus = 1
					m.analyticsStartInput.Blur()
					cmd := m.analyticsEndInput.Focus()
					m.status = "Set time range: end_time"
					return m, cmd
				}

				startStr := strings.TrimSpace(m.analyticsStartInput.Value())
				endStr := strings.TrimSpace(m.analyticsEndInput.Value())
				if (startStr != "" && endStr == "") || (startStr == "" && endStr != "") {
					m.status = "Error: start_time and end_time must be provided together"
					return m, nil
				}

				if startStr == "" {
					m.analyticsStartTime = nil
					m.analyticsEndTime = nil
				} else {
					st, err := time.Parse(time.RFC3339, startStr)
					if err != nil {
						m.status = "Error: invalid start_time (must be RFC3339)"
						return m, nil
					}
					et, err := time.Parse(time.RFC3339, endStr)
					if err != nil {
						m.status = "Error: invalid end_time (must be RFC3339)"
						return m, nil
					}
					if !st.Before(et) {
						m.status = "Error: end_time must be after start_time"
						return m, nil
					}
					m.analyticsStartTime = &st
					m.analyticsEndTime = &et
				}

				if strings.TrimSpace(m.analyticsShortCode) == "" {
					m.mode = modeBrowsing
					m.status = "No selected URL"
					return m, nil
				}

				m.mode = modeViewingAnalytics
				m.analyticsLoading = true
				m.analytics = nil
				m.analyticsScroll = 0
				m.status = "Loading analytics..."
				return m, m.requestGetAnalytics()
			default:
				return m.updateEditor(msg)
			}

		case modeViewingAnalytics:
			switch msg.String() {
			case "b", "esc":
				m.analyticsLoading = false
				m.mode = modeBrowsing
				m.status = "Back to list"
				return m, nil
			case "t":
				m.analyticsLoading = false
				m.editorSession++
				m.mode = modeAnalyticsTimeRange
				m.analyticsRangeFocus = 0

				if m.analyticsStartTime != nil {
					m.analyticsStartInput.SetValue(m.analyticsStartTime.UTC().Format(time.RFC3339Nano))
				} else {
					m.analyticsStartInput.SetValue("")
				}
				if m.analyticsEndTime != nil {
					m.analyticsEndInput.SetValue(m.analyticsEndTime.UTC().Format(time.RFC3339Nano))
				} else {
					m.analyticsEndInput.SetValue("")
				}

				m.analyticsEndInput.Blur()
				cmd := m.analyticsStartInput.Focus()
				m.status = "Set time range: start_time"
				return m, cmd
			case "r":
				if m.analyticsLoading {
					return m, nil
				}
				m.analyticsLoading = true
				m.analytics = nil
				m.analyticsScroll = 0
				m.status = "Refreshing analytics..."
				return m, m.requestGetAnalytics()
			case "j", "down":
				lines := m.analyticsLines()
				visible := m.analyticsVisibleLines()
				maxScroll := 0
				if len(lines) > visible {
					maxScroll = len(lines) - visible
				}
				if m.analyticsScroll < maxScroll {
					m.analyticsScroll++
				}
				return m, nil
			case "k", "up":
				if m.analyticsScroll > 0 {
					m.analyticsScroll--
				}
				return m, nil
			}

		case modeDeleteConfirm:
			if m.deleteLoading {
				return m, nil
			}
			switch msg.String() {
			case "esc", "n":
				m.mode = modeBrowsing
				m.deleteConfirmShortCode = ""
				m.deleteConfirmOriginalURL = ""
				m.status = "Delete cancelled"
				return m, nil
			case "enter", "y":
				if strings.TrimSpace(m.deleteConfirmShortCode) == "" {
					m.mode = modeBrowsing
					m.status = "No selected URL"
					return m, nil
				}
				m.deleteLoading = true
				m.status = fmt.Sprintf("Deleting: %s...", m.deleteConfirmShortCode)
				return m, tea.Batch(m.spinner.Tick, deleteURLCmd(m.cfg, m.deleteConfirmShortCode))
			}

		case modeFiltering:
			switch msg.String() {
			case "esc":
				m.cancelFilter()
			case "enter":
				m.applyFilter()
				m.status = fmt.Sprintf("Filtered to %d/%d", len(m.filtered), len(m.urls))
			default:
				m.filterInput(msg)
			}
			return m, nil

		default:
			switch msg.String() {
			case "r":
				m.loading = true
				m.status = "Refreshing..."
				return m, m.requestListURLs(m.offset)
			case "c":
				m.editorSession++
				m.mode = modeCreating
				m.createInput.SetValue("")
				cmd := m.createInput.Focus()
				m.status = "Create: enter original URL"
				return m, cmd
			case "a":
				if m.loading {
					return m, nil
				}
				if len(m.filtered) == 0 {
					m.status = "No URLs to show analytics for"
					return m, nil
				}
				if m.cursor < 0 || m.cursor >= len(m.filtered) {
					m.status = "No selected URL"
					return m, nil
				}
				m.mode = modeViewingAnalytics
				m.analyticsLoading = true
				m.analytics = nil
				m.analyticsScroll = 0
				m.analyticsShortCode = m.filtered[m.cursor].ShortCode
				m.analyticsStartTime = nil
				m.analyticsEndTime = nil
				m.status = "Loading analytics..."
				return m, m.requestGetAnalytics()
			case "d":
				if m.loading {
					return m, nil
				}
				if len(m.filtered) == 0 {
					m.status = "No URLs to delete"
					return m, nil
				}
				if m.cursor < 0 || m.cursor >= len(m.filtered) {
					m.status = "No selected URL"
					return m, nil
				}
				u := m.filtered[m.cursor]
				m.mode = modeDeleteConfirm
				m.deleteConfirmShortCode = u.ShortCode
				m.deleteConfirmOriginalURL = u.OriginalURL
				m.status = fmt.Sprintf("Confirm delete: %s", u.ShortCode)
				return m, nil
			case "j", "down":
				m.cursorDown()
				return m, nil
			case "k", "up":
				m.cursorUp()
				return m, nil
			case "n":
				return m.nextPage()
			case "p":
				return m.prevPage()
			case "/":
				m.startFilter()
				return m, nil

			}
		}

	case spinner.TickMsg:
		if !m.loading && !m.createLoading && !m.analyticsLoading && !m.deleteLoading {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case listURLsMsg:
		if msg.requestID != m.listRequest {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			if !m.listLoaded {
				m.initialListError = fmt.Sprintf("List failed: %v", msg.err)
			}
			if m.mode != modeBrowsing && m.mode != modeFiltering {
				return m, nil
			}
			m.status = fmt.Sprintf("List failed: %v", msg.err)
			return m, nil
		}
		m.listLoaded = true
		m.initialListError = ""
		if msg.offset != m.offset {
			m.cursor = 0
		}
		m.offset = msg.offset
		m.urls = msg.urls
		m.total = msg.total
		m.refreshFilteredURLs()
		if m.mode != modeBrowsing || m.preserveStatus {
			return m, nil
		}
		m.status = fmt.Sprintf("Loaded %d/%d", len(m.filtered), m.total)
		return m, nil

	case getAnalyticsMsg:
		if msg.requestID != m.analyticsRequest || m.mode != modeViewingAnalytics {
			return m, nil
		}
		m.analyticsLoading = false
		if msg.err != nil {
			if apiErr, ok := msg.err.(*client.APIError); ok {
				m.status = fmt.Sprintf("Analytics failed (%d): %s", apiErr.StatusCode, apiErr.Message)
			} else {
				m.status = fmt.Sprintf("Analytics failed: %v", msg.err)
			}
			return m, nil
		}
		m.analytics = msg.resp
		m.status = "Analytics loaded"
		return m, nil

	case deleteURLMsg:
		m.deleteLoading = false
		m.mode = modeBrowsing
		m.deleteConfirmShortCode = ""
		m.deleteConfirmOriginalURL = ""
		if msg.err != nil {
			if apiErr, ok := msg.err.(*client.APIError); ok {
				if apiErr.StatusCode == 404 {
					m.status = fmt.Sprintf("Delete: %s not found (already deleted?)", msg.shortCode)
					m.loading = true
					return m, m.requestListURLs(m.offset)
				}
				m.status = fmt.Sprintf("Delete failed (%d): %s", apiErr.StatusCode, apiErr.Message)
			} else {
				m.status = fmt.Sprintf("Delete failed: %v", msg.err)
			}
			return m, nil
		}

		if m.total > 0 {
			m.total--
		}

		remaining := make([]tuiURL, 0, len(m.urls))
		for _, u := range m.urls {
			if u.ShortCode == msg.shortCode {
				continue
			}
			remaining = append(remaining, u)
		}
		m.urls = remaining

		m.refreshFilteredURLs()
		m.preserveStatus = true
		m.status = fmt.Sprintf("Deleted: %s", msg.shortCode)
		if m.offset+len(m.urls) < m.total || (len(m.urls) == 0 && m.offset > 0) {
			m.loading = true
			return m, m.requestListURLs(min(m.offset, max(0, (m.total-1)/m.pageSize*m.pageSize)))
		}
		return m, nil

	case createURLMsg:
		m.createLoading = false
		if msg.err != nil {
			if apiErr, ok := msg.err.(*client.APIError); ok {
				m.status = fmt.Sprintf("Create failed (%d): %s", apiErr.StatusCode, apiErr.Message)
			} else {
				m.status = fmt.Sprintf("Create failed: %v", msg.err)
			}
			return m, m.createInput.Focus()
		}
		if msg.resp == nil {
			m.status = "Create failed: empty response"
			return m, m.createInput.Focus()
		}

		m.mode = modeBrowsing
		m.createInput.Blur()
		m.createInput.SetValue("")
		m.preserveStatus = true
		if err := clipboardWriteAll(msg.resp.ShortURL); err != nil {
			m.status = fmt.Sprintf("Created: %s (copy failed: %v)", msg.resp.ShortURL, err)
		} else {
			m.status = fmt.Sprintf("Created: %s (copied to clipboard)", msg.resp.ShortURL)
		}

		// New URLs are listed newest-first, so jump to the first page to make the created URL visible.
		m.cursor = 0

		m.loading = true
		return m, m.requestListURLs(0)
	default:
		return m.updateEditor(msg)
	}

	return m, nil
}

func (m model) updateEditor(msg tea.Msg) (tea.Model, tea.Cmd) {
	var input *textinput.Model
	switch m.mode {
	case modeCreating:
		if m.createLoading {
			return m, nil
		}
		input = &m.createInput
	case modeAnalyticsTimeRange:
		input = &m.analyticsStartInput
		if m.analyticsRangeFocus == 1 {
			input = &m.analyticsEndInput
		}
	default:
		return m, nil
	}
	switch event := msg.(type) {
	case tea.KeyPressMsg:
		if event.String() == "ctrl+v" {
			session := m.editorSession
			return m, func() tea.Msg {
				content, err := clipboardReadAll()
				return clipboardResult{session: session, content: content, err: err}
			}
		}
	case clipboardResult:
		if event.session != m.editorSession {
			return m, nil
		}
		if event.err != nil {
			m.status = fmt.Sprintf("Paste failed: %v", event.err)
			return m, nil
		}
		msg = tea.PasteMsg{Content: event.content}
	}
	var cmd tea.Cmd
	*input, cmd = input.Update(msg)
	return m, cmd
}

func (m model) header() string {
	modeLabel := "Browse"
	switch m.mode {
	case modeFiltering:
		modeLabel = "Filter"
	case modeCreating:
		modeLabel = "Create"
	case modeViewingAnalytics:
		modeLabel = "Analytics"
	case modeAnalyticsTimeRange:
		modeLabel = "Time Range"
	case modeDeleteConfirm:
		modeLabel = "Delete"
	}

	title := styles.TitleStyle.Render(fmt.Sprintf("mjr.wtf TUI · %s", modeLabel))

	baseURL := m.cfg.BaseURL
	if baseURL == "" {
		baseURL = "<empty>"
	}

	baseLabel := styles.MutedStyle.Render("Base URL:")
	baseValue := styles.LinkStyle.Render(terminalText(baseURL))

	return strings.Join([]string{title, "", fmt.Sprintf("%s %s", baseLabel, baseValue)}, "\n")
}

func (m model) View() tea.View {
	header := m.header()
	footer := m.footer()
	content := m.mainLine()
	body := header + "\n\n" + content + "\n\n" + footer
	if m.compactList() || (m.height > 0 && lipgloss.Height(body) > m.height) {
		// Keep the selected row and the footer when there is no room for the header.
		lines := splitRenderedLines(content)
		footerLines := splitRenderedLines(footer)
		switch m.height {
		case 1:
			footerLines = nil
			if m.mode == modeFiltering {
				lines = []string{m.filterPrompt()}
			}
		case 2:
			if m.status != "" || m.mode == modeFiltering {
				footerLines = footerLines[1:]
			} else {
				footerLines = footerLines[:1]
			}
		}
		if m.height > 0 {
			lines = lines[:min(len(lines), m.height-len(footerLines))]
		}
		body = strings.Join(append(lines, footerLines...), "\n")
	}
	if m.width > 0 {
		lines := splitRenderedLines(body)
		for i, line := range lines {
			lines[i] = ansi.Truncate(line, m.width, "…")
		}
		body = strings.Join(lines, "\n")
	}

	v := tea.NewView(body)
	v.AltScreen = true
	return v
}

func (m model) compactList() bool {
	return (m.mode == modeBrowsing || m.mode == modeFiltering) &&
		((m.height > 0 && m.height < 12) || (m.width > 0 && m.width < 60))
}

func (m model) mainLine() string {
	switch m.mode {
	case modeCreating:
		return m.createView()
	case modeAnalyticsTimeRange:
		return m.analyticsTimeRangeView()
	case modeViewingAnalytics:
		return m.analyticsView()
	case modeDeleteConfirm:
		return m.deleteConfirmView()
	default:
		if m.loading {
			return styles.MutedStyle.Render(fmt.Sprintf("%s Loading URLs...", m.spinner.View()))
		}

		if m.initialListError != "" {
			return styles.WarningPanelStyle.Render(styles.ErrorStyle.Render(terminalText(m.initialListError)) + "\nPress [r] to retry.")
		}
		if len(m.filtered) == 0 {
			msgText := "No URLs yet. Press [c] to create one, or [r] to refresh."
			if strings.TrimSpace(m.appliedQuery) != "" {
				msgText = "No matches for filter. Press [/] to change the filter (or [/] then [esc] to clear)."
			} else if m.offset > 0 {
				msgText = "No URLs on this page. Press [p] for previous page, or [r] to refresh."
			}
			msg := styles.MutedStyle.Render(msgText)
			return styles.BorderStyle.Padding(1, 2).Render(msg)
		}

		if m.compactList() {
			visible := len(m.filtered)
			if m.height > 0 {
				visible = min(visible, max(1, m.height-2))
			}
			start := min(max(0, m.cursor-visible/2), len(m.filtered)-visible)
			rows := make([]string, 0, visible)
			for i, u := range m.filtered[start : start+visible] {
				style := styles.UnselectedRowStyle
				if start+i == m.cursor {
					style = styles.SelectedRowStyle
				}
				rows = append(rows, style.Render(terminalText(u.ShortCode)+"  "+terminalText(u.OriginalURL)))
			}
			return strings.Join(rows, "\n")
		}
		urlMax := defaultTableURLWidth
		if m.width > 0 {
			urlMax = m.width - tableURLWidthMargin
			if urlMax < minTableURLWidth {
				urlMax = minTableURLWidth
			}
			if urlMax > maxTableURLWidth {
				urlMax = maxTableURLWidth
			}
		}

		// Reserve eight lines for the surrounding view and three for the table header and borders.
		visible := len(m.filtered)
		if m.height > 0 {
			visible = min(visible, m.height-11)
		}
		start := min(max(0, m.cursor-visible/2), len(m.filtered)-visible)
		rows := make([][]string, 0, visible)
		for _, u := range m.filtered[start : start+visible] {
			created := ""
			if u.CreatedAt != nil {
				created = u.CreatedAt.Format("2006-01-02 15:04:05")
			}
			rows = append(rows, []string{
				terminalText(u.ShortCode),
				created,
				fmt.Sprintf("%d", u.ClickCount),
				truncate(u.OriginalURL, urlMax),
			})
		}

		t := table.New().
			Headers("short_code", "created_at", "click_count", "original_url").
			Rows(rows...).
			Border(lipgloss.RoundedBorder()).
			BorderStyle(lipgloss.NewStyle().Foreground(styles.Overlay0)).
			Wrap(false).
			StyleFunc(func(row, col int) lipgloss.Style {
				cell := styles.UnselectedRowStyle
				switch row {
				case table.HeaderRow:
					cell = styles.TitleStyle
				case m.cursor - start:
					cell = styles.SelectedRowStyle
				}
				cell = cell.Padding(0, 1)
				if col == 2 {
					cell = cell.Align(lipgloss.Right)
				}
				return cell
			})
		if m.width > 0 {
			t.Width(m.width)
		}
		return t.Render()
	}
}

func (m model) createView() string {
	inputBox := styles.InputBoxStyle
	if m.createInput.Focused() {
		inputBox = styles.InputBoxFocusedStyle
	}

	lines := []string{
		styles.TitleStyle.Render("Create URL"),
		"",
		styles.MutedStyle.Render("Original URL:"),
		inputBox.Render(m.createInput.View()),
	}
	if m.createLoading {
		loading := styles.MutedStyle.Render(fmt.Sprintf("%s Creating...", m.spinner.View()))
		lines = append(lines, "", loading)
	}

	return styles.PanelStyle.Render(strings.Join(lines, "\n"))
}

func (m model) deleteConfirmView() string {
	shortCode := styles.TitleStyle.Foreground(styles.Lavender).Render(terminalText(m.deleteConfirmShortCode))
	maxURL := maxDetailURLWidth
	if m.width > 0 {
		maxURL = m.width - detailURLWidthMargin
		if maxURL < minDetailURLWidth {
			maxURL = minDetailURLWidth
		}
	}
	originalURL := styles.LinkStyle.Render(truncate(m.deleteConfirmOriginalURL, maxURL))

	lines := []string{
		styles.WarningStyle.Render("Confirm Delete"),
		"",
		fmt.Sprintf("%s %s", styles.MutedStyle.Render("Short code:"), shortCode),
		fmt.Sprintf("%s %s", styles.MutedStyle.Render("Original URL:"), originalURL),
	}
	if m.deleteLoading {
		loading := styles.MutedStyle.Render(fmt.Sprintf("%s Deleting...", m.spinner.View()))
		lines = append(lines, "", loading)
	}

	return styles.WarningPanelStyle.Render(strings.Join(lines, "\n"))
}

type statusKind int

const (
	statusKindDefault statusKind = iota
	statusKindSuccess
	statusKindError
	statusKindWarning
)

func statusKindFromText(status string) statusKind {
	lower := strings.ToLower(strings.TrimSpace(status))
	if lower == "" {
		return statusKindDefault
	}

	// Prefer errors/warnings first so non-status text (e.g. URLs) can't accidentally override them.
	if strings.HasPrefix(lower, "create failed") || strings.HasPrefix(lower, "delete failed") || strings.HasPrefix(lower, "list failed") || strings.HasPrefix(lower, "analytics failed") || strings.HasPrefix(lower, "failed:") || strings.HasPrefix(lower, "error:") {
		return statusKindError
	}
	if strings.Contains(lower, "not found") {
		return statusKindError
	}
	if strings.HasPrefix(lower, "warn:") || strings.HasPrefix(lower, "warning:") {
		return statusKindWarning
	}

	if strings.HasPrefix(lower, "created:") || strings.HasPrefix(lower, "deleted:") {
		return statusKindSuccess
	}
	if strings.Contains(lower, "success") || strings.Contains(lower, "copied") {
		return statusKindSuccess
	}

	return statusKindDefault
}

func statusStyleForText(status string) lipgloss.Style {
	switch statusKindFromText(status) {
	case statusKindSuccess:
		return styles.SuccessStyle
	case statusKindError:
		return styles.ErrorStyle
	case statusKindWarning:
		return styles.WarningStyle
	default:
		return styles.MutedStyle
	}
}

func (m model) footer() string {
	hintsLine := "[j/k/↑/↓] move  [n/p] page  [/] filter  [c] create  [d] delete  [a] analytics  [r] refresh  [q] quit"
	switch m.mode {
	case modeFiltering:
		hintsLine = "[enter] apply  [esc] clear  [ctrl+c] quit"
	case modeCreating:
		hintsLine = "[enter] submit  [esc] cancel  [ctrl+c] quit"
	case modeViewingAnalytics:
		hintsLine = "[j/k/↑/↓] scroll  [t] time range  [r] refresh  [b/esc] back  [q] quit"
	case modeAnalyticsTimeRange:
		hintsLine = "[tab] switch field  [enter] next/apply  [esc] cancel  [ctrl+c] quit"
	case modeDeleteConfirm:
		hintsLine = "[enter/y] confirm  [esc/n] cancel  [q] quit"
	}

	if m.mode == modeBrowsing && m.width > 0 && m.width < lipgloss.Width(hintsLine) {
		hintsLine = "[j/k] move  [n/p] page  [/] filter  [r] refresh  [q] quit"
	}
	if m.createLoading || m.deleteLoading {
		hintsLine = "[ctrl+c] quit"
	}

	hints := styles.HintStyle.Render(hintsLine)
	status := m.status
	if m.mode == modeFiltering {
		if strings.HasPrefix(status, "List failed:") {
			hints = styles.HintStyle.Render(m.filterPrompt() + "  " + hintsLine)
		} else {
			status = m.filterPrompt()
		}
	}
	if status == "" {
		status = " "
	}
	status = terminalText(status)
	if m.width > 0 {
		status = ansi.Truncate(status, max(0, m.width-styles.StatusBarStyle.GetHorizontalFrameSize()), "…")
	}

	statusRendered := statusStyleForText(status).Render(status)
	statusBox := styles.StatusBarStyle.Render(statusRendered)
	return fmt.Sprintf("%s\n%s", hints, statusBox)
}

func (m model) filterPrompt() string {
	query := terminalText(m.filterQuery)
	if m.width > 0 {
		available := max(0, m.width-styles.StatusBarStyle.GetHorizontalFrameSize()-len("Filter: "))
		query = ansi.TruncateLeft(query, max(0, lipgloss.Width(query)-available), "")
	}
	return "Filter: " + query
}

func (m model) analyticsVisibleLines() int {
	if m.height <= 0 {
		return 20
	}
	// Header, separating blank line, footer and scroll indicator.
	chrome := lipgloss.Height(m.header()) + lipgloss.Height(m.footer()) + 3
	return max(1, m.height-chrome)
}

func (m model) analyticsTimeRangeView() string {
	startBox := styles.InputBoxStyle
	startLabel := styles.MutedStyle.Render("start_time:")
	if m.analyticsStartInput.Focused() {
		startBox = styles.InputBoxFocusedStyle
		startLabel = styles.TitleStyle.Bold(false).Render("start_time:")
	}

	endBox := styles.InputBoxStyle
	endLabel := styles.MutedStyle.Render("end_time:")
	if m.analyticsEndInput.Focused() {
		endBox = styles.InputBoxFocusedStyle
		endLabel = styles.TitleStyle.Bold(false).Render("end_time:")
	}

	lines := []string{
		styles.TitleStyle.Render("Analytics time range (optional)"),
		"",
		styles.MutedStyle.Render("Enter RFC3339 timestamps. Leave both blank for all-time."),
		"",
		startLabel,
		startBox.Render(m.analyticsStartInput.View()),
		"",
		endLabel,
		endBox.Render(m.analyticsEndInput.View()),
	}
	return styles.PanelStyle.Render(strings.Join(lines, "\n"))
}

func (m model) analyticsView() string {
	if m.analyticsLoading {
		return styles.MutedStyle.Render(fmt.Sprintf("%s Loading analytics...", m.spinner.View()))
	}
	if m.analytics == nil {
		return lipgloss.NewStyle().Faint(true).Render("(no analytics loaded)")
	}

	lines := m.analyticsLines()
	if len(lines) == 0 {
		return lipgloss.NewStyle().Faint(true).Render("(no analytics)")
	}

	visible := m.analyticsVisibleLines()
	maxScroll := 0
	if len(lines) > visible {
		maxScroll = len(lines) - visible
	}
	scroll := m.analyticsScroll
	if scroll < 0 {
		scroll = 0
	}
	if scroll > maxScroll {
		scroll = maxScroll
	}

	start := scroll
	end := start + visible
	if end > len(lines) {
		end = len(lines)
	}
	view := lines[start:end]
	if len(lines) > visible {
		indicator := fmt.Sprintf("Scroll: %d-%d of %d", start+1, end, len(lines))
		view = append(view, styles.TitleStyle.Bold(false).Render(indicator))
	}
	return strings.Join(view, "\n")
}

func (m model) analyticsLines() []string {
	if m.analytics == nil {
		return nil
	}

	shortCode := styles.TitleStyle.Foreground(styles.Lavender).Bold(false).Render(terminalText(m.analytics.ShortCode))
	maxURL := maxDetailURLWidth
	if m.width > 0 {
		maxURL = m.width - detailURLWidthMargin
		if maxURL < minDetailURLWidth {
			maxURL = minDetailURLWidth
		}
	}
	originalURL := styles.LinkStyle.Render(truncate(m.analytics.OriginalURL, maxURL))
	totalClicks := styles.SuccessStyle.Bold(true).Render(fmt.Sprintf("%d", m.analytics.TotalClicks))

	rangeLabel := "Time range: all-time"
	if m.analyticsStartTime != nil && m.analyticsEndTime != nil {
		rangeLabel = fmt.Sprintf("Time range: %s → %s", m.analyticsStartTime.UTC().Format(time.RFC3339Nano), m.analyticsEndTime.UTC().Format(time.RFC3339Nano))
	}

	headerLines := []string{
		styles.TitleStyle.Render("Analytics"),
		"",
		fmt.Sprintf("%s %s", styles.MutedStyle.Render("Short code:"), shortCode),
		fmt.Sprintf("%s %s", styles.MutedStyle.Render("Original URL:"), originalURL),
		fmt.Sprintf("%s %s", styles.MutedStyle.Render("Total clicks:"), totalClicks),
		styles.MutedStyle.Render(rangeLabel),
	}
	box := styles.BorderStyle.BorderForeground(styles.Mauve).Padding(1, 2).Render(strings.Join(headerLines, "\n"))

	lines := splitRenderedLines(box)
	lines = append(lines, "")

	lines = append(lines, formatTopMapSection("By country", m.analytics.ByCountry, 50)...)
	lines = append(lines, "")
	lines = append(lines, formatTopMapSection("By referrer", m.analytics.ByReferrer, 50)...)
	if len(m.analytics.ByDate) > 0 {
		lines = append(lines, "")
		lines = append(lines, formatDateMapSection("By date", m.analytics.ByDate, 60)...)
	}

	return lines
}

type kv struct {
	k string
	v int64
}

func splitRenderedLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func formatTopMapSection(title string, in map[string]int64, maxItems int) []string {
	inner := []string{styles.TitleStyle.Bold(true).Render(title), ""}
	if len(in) == 0 {
		inner = append(inner, styles.MutedStyle.Render("(none)"))
		return splitRenderedLines(styles.BorderStyle.Padding(1, 2).Render(strings.Join(inner, "\n")))
	}

	items := make([]kv, 0, len(in))
	for k, v := range in {
		items = append(items, kv{k: k, v: v})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].v == items[j].v {
			return items[i].k < items[j].k
		}
		return items[i].v > items[j].v
	})

	shown := items
	if maxItems > 0 && len(items) > maxItems {
		shown = items[:maxItems]
	}

	baseRowStyle := lipgloss.NewStyle().Background(styles.Surface0).Foreground(styles.Text).Padding(0, 1)
	topRowStyle := lipgloss.NewStyle().Background(styles.Surface1).Foreground(styles.Lavender).Bold(true).Padding(0, 1)
	for i, it := range shown {
		row := fmt.Sprintf("%-32s %10d", truncate(it.k, 32), it.v)
		rowStyle := baseRowStyle
		if i == 0 {
			rowStyle = topRowStyle
		}
		inner = append(inner, rowStyle.Render(row))
	}
	if len(shown) < len(items) {
		inner = append(inner, styles.MutedStyle.Render(fmt.Sprintf("…and %d more", len(items)-len(shown))))
	}

	return splitRenderedLines(styles.BorderStyle.Padding(1, 2).Render(strings.Join(inner, "\n")))
}

func formatDateMapSection(title string, in map[string]int64, maxItems int) []string {
	inner := []string{styles.TitleStyle.Bold(true).Render(title), ""}
	if len(in) == 0 {
		inner = append(inner, styles.MutedStyle.Render("(none)"))
		return splitRenderedLines(styles.BorderStyle.Padding(1, 2).Render(strings.Join(inner, "\n")))
	}

	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	shown := keys
	if maxItems > 0 && len(keys) > maxItems {
		shown = keys[len(keys)-maxItems:]
	}

	rowStyle := lipgloss.NewStyle().Background(styles.Surface0).Foreground(styles.Text).Padding(0, 1)
	for _, k := range shown {
		row := fmt.Sprintf("%s  %10d", terminalText(k), in[k])
		inner = append(inner, rowStyle.Render(row))
	}
	if len(shown) < len(keys) {
		inner = append(inner, styles.MutedStyle.Render(fmt.Sprintf("…and %d older dates omitted", len(keys)-len(shown))))
	}
	return splitRenderedLines(styles.BorderStyle.Padding(1, 2).Render(strings.Join(inner, "\n")))
}
