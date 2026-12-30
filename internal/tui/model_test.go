package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/matt-riley/mjrwtf/internal/client"
	"github.com/matt-riley/mjrwtf/internal/tui/tui_config"
)

func requireModel(t *testing.T, m tea.Model) model {
	t.Helper()
	mm, ok := m.(model)
	if !ok {
		t.Fatalf("expected model, got %T", m)
	}
	return mm
}

func requireCreateURLMsg(t *testing.T, raw tea.Msg) createURLMsg {
	t.Helper()
	msg, ok := raw.(createURLMsg)
	if !ok {
		t.Fatalf("expected createURLMsg, got %T", raw)
	}
	return msg
}

func requireListURLsMsg(t *testing.T, raw tea.Msg) listURLsMsg {
	t.Helper()
	msg, ok := raw.(listURLsMsg)
	if !ok {
		t.Fatalf("expected listURLsMsg, got %T", raw)
	}
	return msg
}

func requireDeleteURLMsg(t *testing.T, raw tea.Msg) deleteURLMsg {
	t.Helper()
	msg, ok := raw.(deleteURLMsg)
	if !ok {
		t.Fatalf("expected deleteURLMsg, got %T", raw)
	}
	return msg
}

func TestModel_Update_Quit(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "abcdef"}, nil)
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd == nil {
		t.Fatalf("expected quit cmd")
	}
}

func TestModel_Update_ListURLsMsgSetsStatus(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "abcdef"}, nil)
	m.loading = true

	m2, _ := m.Update(listURLsMsg{urls: []tuiURL{}, total: 0})
	mm := requireModel(t, m2)
	if mm.loading {
		t.Fatalf("expected loading=false")
	}
	if !strings.Contains(mm.status, "Loaded") {
		t.Fatalf("status=%q", mm.status)
	}
}

func TestModel_View_ShowsBaseURL(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "abcdef"}, nil)
	out := m.View()
	if !strings.Contains(out.Content, "Base URL:") || !strings.Contains(out.Content, "http://example") {
		t.Fatalf("expected base URL line")
	}
}

func TestStatusKindFromText(t *testing.T) {
	tests := []struct {
		name   string
		status string
		want   statusKind
	}{
		{"success_prefix_created", "Created: https://mjr.wtf/abc", statusKindSuccess},
		{"success_prefix_created_lower", "created: https://mjr.wtf/abc", statusKindSuccess},
		{"success_created_url_contains_failed", "Created: https://example.com/payment-failed", statusKindSuccess},
		{"success_prefix_deleted", "Deleted: abc", statusKindSuccess},
		{"success_prefix_deleted_lower", "deleted: abc", statusKindSuccess},
		{"success_contains", "ok - copied to clipboard", statusKindSuccess},
		{"error_failed_not_created", "Failed: resource not created", statusKindError},
		{"error_prefix_create_failed", "Create failed: unauthorized", statusKindError},
		{"error_prefix_list_failed", "List failed: 401", statusKindError},
		{"error_prefix_error", "Error: boom", statusKindError},
		{"error_contains_not_found", "Delete: abc not found", statusKindError},
		{"warning_prefix_warning", "Warning: something", statusKindWarning},
		{"warning_prefix_warn", "Warn: something", statusKindWarning},
		{"default_other", "Loading...", statusKindDefault},
		{"default_empty", " ", statusKindDefault},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := statusKindFromText(tt.status); got != tt.want {
				t.Fatalf("statusKindFromText(%q)=%v want %v", tt.status, got, tt.want)
			}
		})
	}
}

func TestModel_Update_CreateMode_Cancel(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "abcdef"}, nil)
	m.loading = false

	m2, _ := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	mm := requireModel(t, m2)
	if mm.mode != modeCreating {
		t.Fatalf("mode=%v", mm.mode)
	}

	m3, _ := mm.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	mm2 := requireModel(t, m3)
	if mm2.mode != modeBrowsing {
		t.Fatalf("mode=%v", mm2.mode)
	}
}

func TestModel_Update_CreateMode_ValidationStatusShowsErrorPrefix(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "abcdef"}, nil)
	m.loading = false

	m2, _ := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	mm := requireModel(t, m2)
	mm.createInput.SetValue("   ")

	m3, _ := mm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	mm2 := requireModel(t, m3)
	want := "Error: original URL is required"
	if mm2.status != want {
		t.Fatalf("status=%q want %q", mm2.status, want)
	}
}

func TestModel_Update_CreateMode_InvalidURL(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "abcdef"}, nil)
	m.loading = false

	m2, _ := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	mm := requireModel(t, m2)
	mm.createInput.SetValue("ftp://example.com")

	m3, _ := mm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	mm2 := requireModel(t, m3)
	if mm2.status != "Error: original URL must start with http:// or https://" {
		t.Fatalf("status=%q", mm2.status)
	}
	if mm2.createLoading {
		t.Fatalf("expected createLoading=false")
	}
}

func TestCreateURLCmd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path != "/api/urls" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"original_url":"https://example.com"`) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"short_code":"abc123","short_url":"https://mjr.wtf/abc123","original_url":"https://example.com"}`))
	}))
	t.Cleanup(srv.Close)

	msg := requireCreateURLMsg(t, createURLCmd(tui_config.Config{BaseURL: srv.URL, Token: "t"}, "https://example.com")())
	if msg.err != nil {
		t.Fatalf("expected nil err, got %v", msg.err)
	}
	if msg.resp == nil {
		t.Fatalf("expected resp")
	}
	if msg.resp.ShortCode != "abc123" {
		t.Fatalf("ShortCode=%q", msg.resp.ShortCode)
	}
}

func TestCreateURLCmd_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"Unauthorized: invalid token"}`))
	}))
	t.Cleanup(srv.Close)

	msg := requireCreateURLMsg(t, createURLCmd(tui_config.Config{BaseURL: srv.URL, Token: "t"}, "https://example.com")())
	if msg.err == nil {
		t.Fatalf("expected err")
	}
	apiErr, ok := msg.err.(*client.APIError)
	if !ok {
		t.Fatalf("expected *client.APIError, got %T", msg.err)
	}
	if apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("StatusCode=%d", apiErr.StatusCode)
	}
	if apiErr.Message == "" {
		t.Fatalf("expected message")
	}
}

func TestModel_Update_CreateURLMsg_ErrorPreservesInput(t *testing.T) {
	for _, err := range []error{&client.APIError{StatusCode: 401, Message: "Unauthorized"}, errors.New("offline"), nil} {
		m := newModel(tui_config.Config{}, nil)
		m.mode = modeCreating
		m.createLoading = true
		m.createInput.SetValue("https://example.com")
		next, _ := m.Update(createURLMsg{err: err})
		mm := requireModel(t, next)
		if mm.mode != modeCreating || !mm.createInput.Focused() || mm.createInput.Value() != "https://example.com" || !strings.Contains(mm.status, "Create failed") {
			t.Fatal(mm.status)
		}
		next, _ = mm.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		mm = requireModel(t, next)
		if mm.mode != modeBrowsing || mm.createInput.Value() != "" {
			t.Fatal("cancel failed")
		}
	}
}

func TestModel_Update_CreateURLMsg_SuccessCopiesAndRefreshes(t *testing.T) {
	old := clipboardWriteAll
	defer func() { clipboardWriteAll = old }()

	var copied string
	clipboardWriteAll = func(s string) error {
		copied = s
		return nil
	}

	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "abcdef"}, nil)
	m.loading = false
	m.mode = modeCreating
	m.offset = 40
	m.createInput.SetValue("https://example.com")

	m2, cmd := m.Update(createURLMsg{resp: &client.CreateURLResponse{ShortCode: "abc123", ShortURL: "https://mjr.wtf/abc123", OriginalURL: "https://example.com"}})
	mm := requireModel(t, m2)
	if mm.mode != modeBrowsing {
		t.Fatalf("mode=%v", mm.mode)
	}
	if mm.createInput.Value() != "" {
		t.Fatalf("expected createInput cleared")
	}
	if copied != "https://mjr.wtf/abc123" {
		t.Fatalf("copied=%q", copied)
	}
	if !strings.Contains(mm.status, "Created") {
		t.Fatalf("status=%q", mm.status)
	}
	if !mm.loading {
		t.Fatalf("expected loading=true")
	}
	if mm.offset != 40 {
		t.Fatalf("offset=%d", mm.offset)
	}
	if mm.cursor != 0 {
		t.Fatalf("cursor=%d", mm.cursor)
	}
	if cmd == nil {
		t.Fatalf("expected refresh cmd")
	}
}

func TestModel_View_EmptyState_OffsetNonZeroNotMisleading(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.loading = false
	m.offset = 20
	m.urls = nil
	m.filtered = nil

	out := m.View()
	if !strings.Contains(out.Content, "No URLs on this page") {
		t.Fatalf("expected page empty-state, got:\n%s", out.Content)
	}
	if strings.Contains(out.Content, "No URLs yet") {
		t.Fatalf("did not expect global empty-state when offset>0")
	}
}

func TestModel_View_EmptyState_FilterNotMisleading(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.loading = false
	m.appliedQuery = "abc"
	m.urls = nil
	m.filtered = nil

	out := m.View()
	if !strings.Contains(out.Content, "No matches for filter") {
		t.Fatalf("expected filter empty-state, got:\n%s", out.Content)
	}
}

func TestListURLsCmd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/urls" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("limit") != "20" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("offset") != "40" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"urls":[{"id":1,"short_code":"abc123","original_url":"https://example.com","created_at":"2026-01-01T00:00:00Z","created_by":"me","click_count":2}],"total":1,"limit":20,"offset":40}`))
	}))
	t.Cleanup(srv.Close)

	msg := requireListURLsMsg(t, listURLsCmd(tui_config.Config{BaseURL: srv.URL, Token: "t"}, 20, 40, 0)())
	if msg.err != nil {
		t.Fatalf("expected nil err, got %v", msg.err)
	}
	if msg.total != 1 {
		t.Fatalf("total=%d", msg.total)
	}
	if len(msg.urls) != 1 || msg.urls[0].ShortCode != "abc123" {
		t.Fatalf("urls=%v", msg.urls)
	}
	if msg.urls[0].CreatedAt == nil {
		t.Fatalf("expected created_at")
	}

	msg = requireListURLsMsg(t, listURLsCmd(tui_config.Config{BaseURL: ""}, 20, 0, 0)())
	if msg.err == nil {
		t.Fatalf("expected err for empty baseURL")
	}
}

func TestModel_Update_OpenAnalytics(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.loading = false
	m.urls = []tuiURL{{ShortCode: "abc123", OriginalURL: "https://example.com"}}
	m.filtered = m.urls
	m.cursor = 0

	m2, cmd := m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	mm := requireModel(t, m2)
	if mm.mode != modeViewingAnalytics {
		t.Fatalf("mode=%v", mm.mode)
	}
	if !mm.analyticsLoading {
		t.Fatalf("expected analyticsLoading=true")
	}
	if mm.analyticsShortCode != "abc123" {
		t.Fatalf("analyticsShortCode=%q", mm.analyticsShortCode)
	}
	if cmd == nil {
		t.Fatalf("expected cmd")
	}
}

func TestModel_Update_AnalyticsTimeRange_RequiresBoth(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.mode = modeAnalyticsTimeRange
	m.analyticsShortCode = "abc123"
	m.analyticsRangeFocus = 1
	m.analyticsStartInput.SetValue("2025-11-20T00:00:00Z")
	m.analyticsEndInput.SetValue("")

	m2, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	mm := requireModel(t, m2)
	if mm.mode != modeAnalyticsTimeRange {
		t.Fatalf("mode=%v", mm.mode)
	}
	if !strings.Contains(mm.status, "provided together") {
		t.Fatalf("status=%q", mm.status)
	}
}

func TestModel_Update_AnalyticsTimeRange_EndAfterStart(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.mode = modeAnalyticsTimeRange
	m.analyticsShortCode = "abc123"
	m.analyticsRangeFocus = 1
	m.analyticsStartInput.SetValue("2025-11-22T23:59:59Z")
	m.analyticsEndInput.SetValue("2025-11-20T00:00:00Z")

	m2, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	mm := requireModel(t, m2)
	if mm.mode != modeAnalyticsTimeRange {
		t.Fatalf("mode=%v", mm.mode)
	}
	if !strings.Contains(mm.status, "after") {
		t.Fatalf("status=%q", mm.status)
	}
}

func TestModel_Update_AnalyticsTimeRange_SuccessFetches(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.mode = modeAnalyticsTimeRange
	m.analyticsShortCode = "abc123"
	m.analyticsRangeFocus = 1
	m.analyticsStartInput.SetValue("2025-11-20T00:00:00Z")
	m.analyticsEndInput.SetValue("2025-11-22T23:59:59Z")

	m2, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	mm := requireModel(t, m2)
	if mm.mode != modeViewingAnalytics {
		t.Fatalf("mode=%v", mm.mode)
	}
	if !mm.analyticsLoading {
		t.Fatalf("expected analyticsLoading=true")
	}
	if cmd == nil {
		t.Fatalf("expected cmd")
	}
	if mm.analyticsStartTime == nil || mm.analyticsEndTime == nil {
		t.Fatalf("expected times set")
	}
	if !mm.analyticsStartTime.Before(*mm.analyticsEndTime) {
		t.Fatalf("expected start < end")
	}
}

func TestDeleteURLCmd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path != "/api/urls/abc123" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	msg := requireDeleteURLMsg(t, deleteURLCmd(tui_config.Config{BaseURL: srv.URL, Token: "t"}, "abc123")())
	if msg.err != nil {
		t.Fatalf("expected nil err, got %v", msg.err)
	}
	if msg.shortCode != "abc123" {
		t.Fatalf("shortCode=%q", msg.shortCode)
	}
}

func TestModel_Update_OpenDeleteConfirm(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.loading = false
	m.total = 1
	m.urls = []tuiURL{{ShortCode: "abc123", OriginalURL: "https://example.com"}}
	m.filtered = m.urls
	m.cursor = 0

	m2, _ := m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	mm := requireModel(t, m2)
	if mm.mode != modeDeleteConfirm {
		t.Fatalf("mode=%v", mm.mode)
	}
	if mm.deleteConfirmShortCode != "abc123" {
		t.Fatalf("deleteConfirmShortCode=%q", mm.deleteConfirmShortCode)
	}
	if !strings.Contains(mm.status, "Confirm") {
		t.Fatalf("status=%q", mm.status)
	}
}

func TestModel_Update_DeleteConfirm_Cancel(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.mode = modeDeleteConfirm
	m.deleteConfirmShortCode = "abc123"
	m.deleteConfirmOriginalURL = "https://example.com"

	m2, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	mm := requireModel(t, m2)
	if mm.mode != modeBrowsing {
		t.Fatalf("mode=%v", mm.mode)
	}
	if !strings.Contains(mm.status, "cancel") {
		t.Fatalf("status=%q", mm.status)
	}
}

func TestModel_Update_DeleteConfirm_ConfirmStartsDelete(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.mode = modeDeleteConfirm
	m.deleteConfirmShortCode = "abc123"

	m2, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	mm := requireModel(t, m2)
	if !mm.deleteLoading {
		t.Fatalf("expected deleteLoading=true")
	}
	if cmd == nil {
		t.Fatalf("expected cmd")
	}
}

func TestModel_Update_DeleteURLMsg_SuccessRemovesItem(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.loading = false
	m.total = 2
	m.urls = []tuiURL{{ShortCode: "abc123"}, {ShortCode: "def456"}}
	m.filtered = m.urls
	m.cursor = 0

	m2, _ := m.Update(deleteURLMsg{shortCode: "abc123"})
	mm := requireModel(t, m2)
	if len(mm.urls) != 1 || mm.urls[0].ShortCode != "def456" {
		t.Fatalf("urls=%v", mm.urls)
	}
	if mm.total != 1 {
		t.Fatalf("total=%d", mm.total)
	}
	if !strings.Contains(mm.status, "Deleted") {
		t.Fatalf("status=%q", mm.status)
	}
}

func TestModel_Update_DeleteURLMsg_NotFoundRefreshes(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.loading = false

	m2, cmd := m.Update(deleteURLMsg{shortCode: "abc123", err: &client.APIError{StatusCode: 404, Message: "Not found"}})
	mm := requireModel(t, m2)
	if !mm.loading {
		t.Fatalf("expected loading=true")
	}
	if cmd == nil {
		t.Fatalf("expected cmd")
	}
	if !strings.Contains(mm.status, "not found") {
		t.Fatalf("status=%q", mm.status)
	}
}

func TestModel_Update_DeleteURLMsg_APIErrorDoesNotRefresh(t *testing.T) {
	m := newModel(tui_config.Config{BaseURL: "http://example", Token: "t"}, nil)
	m.loading = false
	m.mode = modeDeleteConfirm
	m.deleteLoading = true
	m.deleteConfirmShortCode = "abc123"
	m.deleteConfirmOriginalURL = "https://example.com"

	m2, cmd := m.Update(deleteURLMsg{shortCode: "abc123", err: &client.APIError{StatusCode: 401, Message: "Unauthorized"}})
	mm := requireModel(t, m2)
	if mm.deleteLoading {
		t.Fatalf("expected deleteLoading=false")
	}
	if mm.mode != modeBrowsing {
		t.Fatalf("mode=%v", mm.mode)
	}
	if cmd != nil {
		t.Fatalf("expected no cmd")
	}
	if mm.loading {
		t.Fatalf("expected loading=false")
	}
	if !strings.Contains(mm.status, "Delete failed (401)") {
		t.Fatalf("status=%q", mm.status)
	}
	if mm.deleteConfirmShortCode != "" || mm.deleteConfirmOriginalURL != "" {
		t.Fatalf("expected confirm fields cleared")
	}
}

func TestEditorKeys(t *testing.T) {
	m := newModel(tui_config.Config{}, nil)
	m.loading = false
	m.urls = []tuiURL{{ShortCode: "abc"}}
	m.filtered = m.urls
	typeKeys := func(keys string) {
		for _, key := range keys {
			next, cmd := m.Update(tea.KeyPressMsg{Code: key, Text: string(key)})
			m = requireModel(t, next)
			if cmd != nil && m.mode != modeCreating {
				t.Fatalf("unexpected command on %q", key)
			}
		}
	}
	typeKeys("/dynamic")
	if m.mode != modeFiltering || m.filterQuery != "dynamic" || m.deleteLoading {
		t.Fatalf("filter=%q mode=%v", m.filterQuery, m.mode)
	}
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = requireModel(t, next)
	typeKeys("chttps://example.com/?q=test")
	if m.createInput.Value() != "https://example.com/?q=test" {
		t.Fatal(m.createInput.Value())
	}
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = requireModel(t, next)
	typeKeys("d")
	if m.mode != modeDeleteConfirm || m.deleteLoading {
		t.Fatal("expected confirmation")
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if !requireModel(t, next).deleteLoading || cmd == nil {
		t.Fatal("expected confirmed delete")
	}
}

func TestPendingMutation(t *testing.T) {
	original := clipboardWriteAll
	clipboardWriteAll = func(string) error { return nil }
	t.Cleanup(func() { clipboardWriteAll = original })
	for _, operation := range []string{"Create", "Delete"} {
		for _, fail := range []bool{false, true} {
			t.Run(operation, func(t *testing.T) {
				started := make(chan struct{})
				release := make(chan struct{})
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					close(started)
					<-release
					if fail {
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if operation == "Create" {
						w.WriteHeader(http.StatusCreated)
						_, _ = io.WriteString(w, `{"short_code":"abc","short_url":"https://example.com/abc"}`)
					} else {
						w.WriteHeader(http.StatusNoContent)
					}
				}))
				defer srv.Close()
				released := false
				defer func() {
					if !released {
						close(release)
					}
				}()
				m := newModel(tui_config.Config{BaseURL: srv.URL, Token: "t"}, nil)
				m.loading = false
				m.urls = []tuiURL{{ShortCode: "abc"}}
				m.filtered = m.urls
				update := func(msg tea.Msg) tea.Cmd {
					next, cmd := m.Update(msg)
					m = requireModel(t, next)
					return cmd
				}
				if operation == "Create" {
					update(tea.KeyPressMsg{Code: 'c', Text: "c"})
					m.createInput.SetValue("https://example.com")
				} else {
					update(tea.KeyPressMsg{Code: 'd', Text: "d"})
					update(tea.KeyPressMsg{Code: 'n', Text: "n"})
					if m.mode != modeBrowsing || m.status != "Delete cancelled" {
						t.Fatal(m.status)
					}
					update(tea.KeyPressMsg{Code: 'd', Text: "d"})
				}
				enter := tea.KeyPressMsg{Code: tea.KeyEnter}
				batch, ok := update(enter)().(tea.BatchMsg)
				if !ok || len(batch) != 2 {
					t.Fatal("expected mutation and spinner")
				}
				result := make(chan tea.Msg, 1)
				go func() { result <- batch[1]() }()
				select {
				case <-started:
				case msg := <-result:
					t.Fatalf("request finished early: %v", msg)
				}
				for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEscape}, {Code: 'n', Text: "n"}, enter, {Code: 'y', Text: "y"}} {
					if update(key) != nil || (!m.createLoading && !m.deleteLoading) || strings.Contains(m.status, "cancel") {
						t.Fatalf("pending %s: %s", operation, m.status)
					}
				}
				close(release)
				released = true
				update(<-result)
				expectedMode := modeBrowsing
				if fail && operation == "Create" {
					expectedMode = modeCreating
				}
				if m.mode != expectedMode || m.createLoading || m.deleteLoading || strings.Contains(m.status, "failed") != fail {
					t.Fatal(m.status)
				}
			})
		}
	}
}

func TestListWhileEditing(t *testing.T) {
	for _, key := range []rune{'c', '/'} {
		m := newModel(tui_config.Config{}, nil)
		m.urls = []tuiURL{{ShortCode: "abc"}, {ShortCode: "def"}}
		m.filtered = m.urls
		m.cursor = 1
		next, _ := m.Update(tea.KeyPressMsg{Code: key, Text: string(key)})
		m = requireModel(t, next)
		next, _ = m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		m = requireModel(t, next)
		next, _ = m.Update(listURLsMsg{urls: m.urls, total: 2})
		got := requireModel(t, next)
		if got.mode != m.mode || got.cursor != 1 || got.createInput.Value() != m.createInput.Value() || got.filterQuery != m.filterQuery || len(got.filtered) != 2 {
			t.Fatalf("editor interrupted for %q", key)
		}
	}
}

func TestAnalyticsResponseOrder(t *testing.T) {
	m := newModel(tui_config.Config{}, nil)
	m.loading = false
	m.urls = []tuiURL{{ShortCode: "abc"}, {ShortCode: "def"}}
	m.filtered = m.urls
	update := func(msg tea.Msg) tea.Cmd {
		next, cmd := m.Update(msg)
		m = requireModel(t, next)
		return cmd
	}
	key := func(k rune) tea.Cmd { return update(tea.KeyPressMsg{Code: k, Text: string(k)}) }
	response := func(cmd tea.Cmd) getAnalyticsMsg {
		t.Helper()
		batch, ok := cmd().(tea.BatchMsg)
		if !ok || len(batch) != 2 {
			t.Fatal("expected analytics request")
		}
		msg, ok := batch[1]().(getAnalyticsMsg)
		if !ok {
			t.Fatal("expected analytics response")
		}
		return msg
	}
	old := response(key('a'))
	update(tea.KeyPressMsg{Code: tea.KeyEscape})
	key('j')
	current := response(key('a'))
	current.err = nil
	current.resp = &client.GetAnalyticsResponse{}
	update(current)
	update(old)
	if m.analytics != current.resp || m.status != "Analytics loaded" {
		t.Fatal(m.status)
	}
	key('t')
	m.analyticsStartInput.SetValue("2025-11-20T00:00:00Z")
	m.analyticsEndInput.SetValue("2025-11-22T23:59:59Z")
	m.analyticsRangeFocus = 1
	latest := response(update(tea.KeyPressMsg{Code: tea.KeyEnter}))
	update(current)
	if !m.analyticsLoading || m.analytics != nil {
		t.Fatal("stale range applied")
	}
	update(latest)
	update(current)
	if m.analyticsLoading || m.analytics != nil || !strings.Contains(m.status, "failed") {
		t.Fatal(m.status)
	}
}

func TestEditorPaste(t *testing.T) {
	m := newModel(tui_config.Config{}, nil)
	update := func(msg tea.Msg) tea.Cmd {
		next, cmd := m.Update(msg)
		m = requireModel(t, next)
		return cmd
	}
	update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	update(tea.PasteMsg{Content: "https://example.com/?q=test"})
	if m.createInput.Value() != "https://example.com/?q=test" {
		t.Fatal(m.createInput.Value())
	}
	update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.mode = modeViewingAnalytics
	update(tea.KeyPressMsg{Code: 't', Text: "t"})
	update(tea.PasteMsg{Content: "2025-11-20T00:00:00Z"})
	update(tea.KeyPressMsg{Code: tea.KeyTab})
	update(tea.PasteMsg{Content: "2025-11-22T23:59:59Z"})
	if m.analyticsStartInput.Value() != "2025-11-20T00:00:00Z" || m.analyticsEndInput.Value() != "2025-11-22T23:59:59Z" {
		t.Fatal("incorrect time fields")
	}
}

func TestEditorClipboard(t *testing.T) {
	original := clipboardReadAll
	clipboardReadAll = func() (string, error) { return "abc", nil }
	t.Cleanup(func() { clipboardReadAll = original })
	m := newModel(tui_config.Config{}, nil)
	m.mode = modeViewingAnalytics
	update := func(msg tea.Msg) tea.Cmd {
		next, cmd := m.Update(msg)
		m = requireModel(t, next)
		return cmd
	}
	update(tea.KeyPressMsg{Code: 't', Text: "t"})
	paste := tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl}
	cmd := update(paste)
	if cmd == nil {
		t.Fatal("missing clipboard command")
	}
	update(cmd())
	if m.analyticsStartInput.Value() != "abc" || m.analyticsEndInput.Value() != "" {
		t.Fatal("clipboard applied incorrectly")
	}
	cmd = update(paste)
	update(tea.KeyPressMsg{Code: tea.KeyTab})
	update(cmd())
	if m.analyticsStartInput.Value() != "abc" || m.analyticsEndInput.Value() != "" {
		t.Fatal("late clipboard result changed a field")
	}
}

func TestBrowseTable(t *testing.T) {
	m := newModel(tui_config.Config{}, nil)
	m.loading = false
	created := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	m.filtered = []tuiURL{{ShortCode: "abc123", OriginalURL: "https://example.com", CreatedAt: &created, ClickCount: 42}}
	view := m.View().Content
	var borders, rows int
	for _, line := range strings.Split(ansi.Strip(view), "\n") {
		if strings.Contains(line, "│┬│") {
			t.Fatal("boxed border")
		}
		if strings.HasPrefix(line, "╭") && strings.HasSuffix(line, "╮") {
			borders++
		}
		if strings.Contains(line, "abc123") && strings.Contains(line, "https://example.com") && strings.Contains(line, "2026-03-01 12:00:00") && strings.Contains(line, "42") {
			rows++
		}
	}
	if borders != 1 || rows != 1 {
		t.Fatalf("invalid table: %s", view)
	}
}

func TestBrowseViewport(t *testing.T) {
	m := newModel(tui_config.Config{}, nil)
	m.loading = false
	for i := range 20 {
		m.urls = append(m.urls, tuiURL{ShortCode: fmt.Sprintf("code%02d", i), OriginalURL: "https://example.com"})
	}
	m.filterQuery = "code"
	m.applyFilter()
	check := func(height int) {
		t.Helper()
		next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: height})
		m = requireModel(t, next)
		view := ansi.Strip(m.View().Content)
		if strings.Count(view, "\n")+1 > height || !strings.Contains(view, m.filtered[m.cursor].ShortCode) || height > 1 && !strings.Contains(view, "move") {
			t.Fatalf("height %d, cursor %d: %s", height, m.cursor, view)
		}
	}
	for range 20 {
		m.cursorDown()
		check(12)
	}
	check(1)
	check(8)
	check(32)
	for range 20 {
		m.cursorUp()
		check(15)
	}
}

func TestPageOffsets(t *testing.T) {
	for _, tc := range []struct {
		total    int
		lastPage bool
	}{{21, false}, {41, false}, {21, true}} {
		var server []client.URLResponse
		for i := range tc.total {
			server = append(server, client.URLResponse{ShortCode: fmt.Sprintf("code%d", i)})
		}
		var fail, deleted atomic.Bool
		currentURLs := func() []client.URLResponse {
			items := server
			if deleted.Load() {
				if tc.lastPage {
					items = items[:20]
				} else {
					items = items[1:]
				}
			}
			return items
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if fail.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			items := currentURLs()
			offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			page := items[offset:min(offset+20, len(items))]
			_ = json.NewEncoder(w).Encode(map[string]any{"urls": page, "total": len(items)})
		}))
		t.Cleanup(srv.Close)
		m := newModel(tui_config.Config{BaseURL: srv.URL, Token: "t"}, nil)
		load := func(cmd tea.Cmd, offset int) {
			t.Helper()
			if cmd == nil {
				t.Fatal("missing request")
			}
			batch, ok := cmd().(tea.BatchMsg)
			if !ok {
				t.Fatal("missing batch")
			}
			next, _ := m.Update(batch[1]())
			m = requireModel(t, next)
			items := currentURLs()
			page := items[offset:min(offset+20, len(items))]
			if m.offset != offset || len(m.filtered) != len(page) {
				t.Fatalf("offset %d: %v", m.offset, m.filtered)
			}
			for i, item := range page {
				if m.filtered[i].ShortCode != item.ShortCode {
					t.Fatalf("page %d: %v", offset, m.filtered)
				}
			}
		}
		load(m.Init(), 0)
		if tc.lastPage {
			next, cmd := m.nextPage()
			m = requireModel(t, next)
			load(cmd, 20)
		}
		deleted.Store(true)
		code := m.filtered[0].ShortCode
		next, cmd := m.Update(deleteURLMsg{shortCode: code})
		m = requireModel(t, next)
		load(cmd, 0)
		if tc.total != 41 {
			if _, cmd = m.nextPage(); cmd != nil {
				t.Fatal("unexpected page")
			}
			continue
		}
		for _, offset := range []int{20, 0, 20} {
			for _, failure := range []bool{true, false} {
				fail.Store(failure)
				expected := offset
				if failure {
					expected = m.offset
				}
				if offset == 0 {
					next, cmd = m.prevPage()
				} else {
					next, cmd = m.nextPage()
				}
				m = requireModel(t, next)
				load(cmd, expected)
			}
		}
	}
}

func TestInitialListError(t *testing.T) {
	for _, err := range []error{&client.APIError{StatusCode: 401, Message: "Unauthorized"}, errors.New("connection refused")} {
		m := newModel(tui_config.Config{}, nil)
		next, _ := m.Update(listURLsMsg{err: err})
		m = requireModel(t, next)
		panel := m.mainLine()
		if strings.Contains(panel, "No URLs yet") || !strings.Contains(panel, err.Error()) || !strings.Contains(panel, "[r]") {
			t.Fatal(panel)
		}
		next, _ = m.Update(listURLsMsg{})
		m = requireModel(t, next)
		if !strings.Contains(m.mainLine(), "No URLs yet") {
			t.Fatal(m.mainLine())
		}
		next, _ = m.Update(listURLsMsg{urls: []tuiURL{{ShortCode: "abc123"}}, total: 1})
		m = requireModel(t, next)
		next, _ = m.Update(listURLsMsg{err: err})
		m = requireModel(t, next)
		if !strings.Contains(m.mainLine(), "abc123") || !strings.Contains(m.status, "List failed") {
			t.Fatal(m.View().Content)
		}
	}
}

func TestAnalyticsRangeDraft(t *testing.T) {
	m := newModel(tui_config.Config{}, nil)
	m.mode = modeViewingAnalytics
	m.analyticsShortCode = "abc123"
	m.analytics = &client.GetAnalyticsResponse{TotalClicks: 42}
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	m.analyticsStartTime = &start
	m.analyticsEndTime = &end
	original := m.analyticsView()
	edit := func(from, to string) {
		t.Helper()
		next, _ := m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
		m = requireModel(t, next)
		m.analyticsStartInput.SetValue(from)
		m.analyticsEndInput.SetValue(to)
		for range 2 {
			next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			m = requireModel(t, next)
		}
	}
	for _, invalid := range []string{"bad", end.Format(time.RFC3339)} {
		edit(invalid, start.Format(time.RFC3339))
		if m.mode != modeAnalyticsTimeRange {
			t.Fatal(m.status)
		}
		next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		m = requireModel(t, next)
		if m.analyticsView() != original {
			t.Fatal(m.analyticsView())
		}
	}
	later := end.Add(time.Hour)
	edit(end.Format(time.RFC3339), later.Format(time.RFC3339))
	if m.analyticsStartTime == nil || m.analyticsEndTime == nil || !m.analyticsStartTime.Equal(end) || !m.analyticsEndTime.Equal(later) {
		t.Fatal(m.status)
	}
	edit("", "")
	if m.analyticsStartTime != nil || m.analyticsEndTime != nil {
		t.Fatal("range retained")
	}
}

func TestAnalyticsRangeRoundTrip(t *testing.T) {
	for _, tc := range []struct{ from, to, wantFrom, wantTo string }{
		{"2026-03-01T12:00:00.100Z", "2026-03-01T12:00:00.900Z", "2026-03-01T12:00:00.1Z", "2026-03-01T12:00:00.9Z"},
		{"2026-03-01T13:00:00+01:00", "2026-03-01T13:01:00+01:00", "2026-03-01T12:00:00Z", "2026-03-01T12:01:00Z"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			if q.Get("start_time") != tc.wantFrom || q.Get("end_time") != tc.wantTo {
				t.Errorf("range: %v", q)
			}
			_, _ = io.WriteString(w, "{}")
		}))
		t.Cleanup(srv.Close)
		m := newModel(tui_config.Config{BaseURL: srv.URL, Token: "t"}, nil)
		m.mode = modeAnalyticsTimeRange
		m.analyticsShortCode = "abc123"
		m.analyticsRangeFocus = 1
		m.analyticsStartInput.SetValue(tc.from)
		m.analyticsEndInput.SetValue(tc.to)
		next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		m = requireModel(t, next)
		batch, ok := cmd().(tea.BatchMsg)
		if !ok {
			t.Fatal("missing request")
		}
		next, _ = m.Update(batch[1]())
		m = requireModel(t, next)
		if !strings.Contains(m.analyticsView(), tc.wantFrom+" → "+tc.wantTo) {
			t.Fatal(m.analyticsView())
		}
		next, _ = m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
		m = requireModel(t, next)
		if m.analyticsStartInput.Value() != tc.wantFrom || m.analyticsEndInput.Value() != tc.wantTo {
			t.Fatal(m.View().Content)
		}
	}
}
