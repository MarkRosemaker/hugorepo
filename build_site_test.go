package hugorepo

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MarkRosemaker/ghrepo"
)

// fakeSiteBuild stands in for a Hugo build of the site --source names into
// --destination. Like a real one it writes into the project, and its second
// build renders what the hugo_stats.json of the first holds.
const fakeSiteBuild = `
src=
dest=
while [ $# -gt 0 ]; do
	case "$1" in
	--source) src=$2; shift ;;
	--destination) dest=$2; shift ;;
	esac
	shift
done
[ -f "$src/content/_index.md" ] || { echo 'WARN  a page is odd'; echo 'building'; echo 'ERROR no content'; exit 1; }
mkdir -p "$dest"
touch "$src/.hugo_build.lock"
if [ -f "$src/hugo_stats.json" ]; then echo pruned > "$dest/index.html"; else echo unpruned > "$dest/index.html"; fi
echo '{}' > "$src/hugo_stats.json"
`

func TestBuildSite(t *testing.T) {
	site := map[string]string{
		"go.mod":            "module example.com/site\n",
		"content/_index.md": "Home",
		"package.json":      "{}",
		"package-lock.json": "{}",
	}

	t.Run("built twice in a copy, into the destination", func(t *testing.T) {
		repo := newTestRepo(t, "site", site)

		bin, hugoLog := fakeTool(t, "hugo", fakeSiteBuild)
		repo.Hugo = bin

		npm, npmLog := fakeTool(t, "npm", "")
		onPath(t, npm)

		before := snapshot(t, repo)
		dest := filepath.Join(t.TempDir(), "public")

		if err := repo.BuildSite(t.Context(), dest); err != nil {
			t.Fatal(err)
		}

		if b, err := os.ReadFile(filepath.Join(dest, "index.html")); err != nil || string(b) != "pruned\n" {
			t.Errorf("the destination holds %q, %v, want the second build's page", b, err)
		}

		builds := calls(t, hugoLog)
		if len(builds) != 2 {
			t.Fatalf("hugo ran %d times, want twice: %q", len(builds), builds)
		}

		for _, b := range builds {
			if !strings.Contains(b, "--destination "+dest+" --cleanDestinationDir --gc --minify") ||
				strings.Contains(b, "/test/site ") {
				t.Errorf("hugo ran %q, want a minified build of the copy into a destination it cleans", b)
			}
		}

		if runs := calls(t, npmLog); len(runs) != 1 || !strings.HasPrefix(runs[0], "ci --prefix ") ||
			strings.Contains(runs[0], "/test/site ") {
			t.Errorf("npm ran %q, want ci in the copy", runs)
		}

		if after := snapshot(t, repo); !maps.Equal(after, before) {
			t.Errorf("the build changed the repository:\nbefore %v\nafter  %v", before, after)
		}
	})

	t.Run("a failed build says its warnings and errors", func(t *testing.T) {
		files := maps.Clone(site)
		delete(files, "content/_index.md")
		files["layouts/index.html"] = "home"

		repo := newTestRepo(t, "site", files)
		repo.Hugo, _ = fakeTool(t, "hugo", fakeSiteBuild)

		npm, _ := fakeTool(t, "npm", "")
		onPath(t, npm)

		err := repo.BuildSite(t.Context(), filepath.Join(t.TempDir(), "public"))

		execErr, ok := errors.AsType[ghrepo.ExecError](err)
		if !ok || execErr.Out != "WARN  a page is odd\nERROR no content" {
			t.Errorf("got %v, want the build's warnings and errors alone", err)
		}
	})
}
