package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/mod/modfile"
)

func TestFixtureAppsDeclareToolsAndLocalReplaceInGoMod(t *testing.T) {
	t.Helper()

	root := repoRootPath(t)
	rootMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	require.NoError(t, err)
	framework, err := modfile.Parse("go.mod", rootMod, nil)
	require.NoError(t, err)
	versions := make(map[string]string)
	for _, dep := range framework.Require {
		versions[dep.Mod.Path] = dep.Mod.Version
	}

	fixturesDir := filepath.Join(root, "e2e", "testdata")
	entries, err := os.ReadDir(fixturesDir)
	require.NoError(t, err)

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		goModPath := filepath.Join(fixturesDir, entry.Name(), "go.mod")
		goMod, err := os.ReadFile(goModPath)
		require.NoError(t, err, "%s missing go.mod", entry.Name())

		contents := string(goMod)
		require.Contains(t, contents, "module example.com/no-js-e2e/"+entry.Name())
		require.Contains(t, contents, "tool (")
		require.Contains(t, contents, "github.com/RevoTale/no-js/v2/cmd/no-js")
		require.Contains(t, contents, "github.com/RevoTale/no-js/v2/cmd/templgen")
		require.Contains(t, contents, "replace github.com/RevoTale/no-js/v2 => ../../..")

		goSumPath := filepath.Join(fixturesDir, entry.Name(), "go.sum")
		goSum, err := os.ReadFile(goSumPath)
		require.NoError(t, err, "%s missing go.sum", entry.Name())
		for _, path := range []string{
			"github.com/a-h/templ",
			"github.com/evanw/esbuild",
			"github.com/nicksnyder/go-i18n/v2",
			"github.com/tdewolff/parse/v2",
			"go.yaml.in/yaml/v3",
			"golang.org/x/mod",
			"golang.org/x/text",
		} {
			require.Contains(t, versions, path)
			dep := path + " " + versions[path]
			line := dep
			if path != "github.com/a-h/templ" {
				line += " // indirect"
			}
			require.Contains(t, contents, line+"\n", goModPath)
			require.Contains(t, string(goSum), dep+" h1:", goSumPath)
			require.Contains(t, string(goSum), dep+"/go.mod h1:", goSumPath)
		}

		serverPath := filepath.Join(fixturesDir, entry.Name(), "cmd", "server", "main.go")
		_, err = os.Stat(serverPath)
		require.NoError(t, err, "%s missing cmd/server/main.go", entry.Name())

		probePath := filepath.Join(fixturesDir, entry.Name(), "cmd", "probe", "main.go")
		_, err = os.Stat(probePath)
		require.ErrorIs(t, err, os.ErrNotExist, "%s still has cmd/probe/main.go", entry.Name())
	}
}
