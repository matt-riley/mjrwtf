package pages

import (
	"fmt"
	"strings"
	"testing"

	"github.com/matt-riley/mjrwtf/internal/application"
	"github.com/stretchr/testify/require"
)

func TestDashboardClickSummaryIsPageScoped(t *testing.T) {
	for offset, count := range []int64{8, 2, 0} {
		code := fmt.Sprintf("abc%d", offset)
		rows := []application.URLResponse{{ShortCode: code, ClickCount: count}}
		var html strings.Builder
		err := Dashboard(rows, func(code string) string { return "https://sho.rt/" + code }, map[string]int64{code: count}, 3, 1, offset, "", true).Render(t.Context(), &html)
		require.NoError(t, err)
		require.Regexp(t, `Total URLs</p>\s*<p[^>]*>3</p>`, html.String())
		require.Regexp(t, fmt.Sprintf(`Clicks on this page</p>\s*<p[^>]*>%d</p>`, count), html.String())
		require.Regexp(t, fmt.Sprintf(`Average clicks per URL on this page</p>\s*<p[^>]*>%d\.0</p>`, count), html.String())
	}
	var html strings.Builder
	require.NoError(t, Dashboard(nil, nil, nil, 0, 1, 0, "", true).Render(t.Context(), &html))
	require.Contains(t, html.String(), "No URLs Yet")
	require.NotContains(t, html.String(), "Clicks on this page")
}
