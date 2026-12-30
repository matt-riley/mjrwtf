package ci

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestReleasePublishesCreatedTag(t *testing.T) {
	var workflow struct {
		Jobs map[string]struct {
			Needs string
			If    string
			Uses  string
			With  map[string]string
		}
	}
	path := filepath.Join(filepath.Dir(scriptPath(t)), "..", ".github", "workflows", "release-please.yml")
	contents, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(contents, &workflow))
	publish, ok := workflow.Jobs["publish"]
	require.True(t, ok, "release creation must explicitly invoke publication")
	require.Equal(t, "release-please", publish.Needs)
	require.Contains(t, publish.If, "needs.release-please.outputs.release_created == 'true'")
	require.Equal(t, "./.github/workflows/goreleaser.yml", publish.Uses)
	require.Equal(t, "${{ needs.release-please.outputs.tag_name }}", publish.With["tag"])
}
