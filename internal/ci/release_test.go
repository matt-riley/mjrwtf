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

func TestReleaseGates(t *testing.T) {
	type job struct {
		Needs       string
		If          string
		Uses        string
		With        map[string]string
		Steps       []struct{ Run string }
		Concurrency struct{ Group string }
	}
	load := func(file string) map[string]job {
		t.Helper()
		path := filepath.Join(filepath.Dir(scriptPath(t)), "..", ".github", "workflows", file+".yml")
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		var workflow struct{ Jobs map[string]job }
		require.NoError(t, yaml.Unmarshal(data, &workflow))
		return workflow.Jobs
	}
	commands := func(j job) string {
		var result string
		for _, step := range j.Steps {
			result += step.Run + "\n"
		}
		return result
	}
	ci := load("ci")
	require.Equal(t, "true", ci["go-ci"].With["run-race"])
	require.Contains(t, ci["go-ci"].Concurrency.Group, "github.run_id")
	require.Contains(t, ci["lint"].Concurrency.Group, "github.run_id")
	require.Contains(t, ci["browser"].Uses, "playwright-e2e.yml")
	for _, script := range []string{"test-entrypoint.sh", "test-image-health.sh", "test-release-images.sh"} {
		require.Contains(t, commands(ci["container"]), script)
	}
	release := load("release-please")
	require.Equal(t, "checked-main", release["release-please"].Needs)
	require.Contains(t, commands(release["checked-main"]), "gh run watch")
	require.Contains(t, commands(release["checked-main"]), "--exit-status")
	require.Contains(t, release["release-please"].If, "needs.checked-main.outputs.current == 'true'")
	require.Contains(t, commands(release["checked-main"]), "head_sha=$SHA")
	assets := load("goreleaser")
	require.Contains(t, commands(assets["goreleaser"]), "head_sha=$sha")
	require.Equal(t, "goreleaser", assets["images"].Needs)
	images := load("docker-publish")
	require.Equal(t, "docker-publish", images["promote"].Needs)
	require.Equal(t, "mjrwtf-floating-image-tags", images["promote"].Concurrency.Group)
	require.Contains(t, commands(images["docker-publish"]), "release-images.sh build")
	require.Contains(t, commands(images["promote"]), "release-images.sh promote")
}
