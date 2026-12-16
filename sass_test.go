package hugorepo

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MarkRosemaker/ghrepo"
)

// fakeMigrator puts a fake sass-migrator first on PATH that runs script and
// logs each run's arguments, each in brackets, one run a line.
func fakeMigrator(t *testing.T, script string) (log string) {
	t.Helper()

	log = filepath.Join(t.TempDir(), "runs")
	bin, _ := fakeTool(t, "sass-migrator",
		`for a; do printf '[%s]' "$a"; done >> `+log+"\necho >> "+log+"\n"+script)
	onPath(t, bin)

	return log
}

// runs returns what a fake migrator logged, one run each.
func runs(t *testing.T, log string) []string {
	t.Helper()

	data, err := os.ReadFile(log)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		t.Fatal(err)
	}

	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func TestMigrateSass(t *testing.T) {
	t.Run("the repository's own stylesheets are migrated", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{
			"go.mod":                                   "module example.com/x\n",
			"assets/css/x.scss":                        "",
			"assets/css/indented.sass":                 "",
			"assets/css/plain.css":                     "",
			"assets/css/x.scss.html":                   "",
			"assets/css/old.scss/notes.txt":            "",
			"exampleSite/example scss/main.scss":       "",
			"exampleSite/_vendor/example.com/y/y.scss": "",
			"exampleSite/node_modules/z/z.scss":        "",
			"_vendor/example.com/y/assets/y.scss":      "",
		})
		log := fakeMigrator(t, "")

		if err := repo.MigrateSass(t.Context()); err != nil {
			t.Fatal(err)
		}

		sheets := "[assets/css/indented.sass][assets/css/x.scss][exampleSite/example scss/main.scss]"
		want := []string{"[division]" + sheets, "[if-function]" + sheets}

		if got := runs(t, log); !slices.Equal(got, want) {
			t.Errorf("sass-migrator ran\n  %q\nwant\n  %q", got, want)
		}
	})

	t.Run("a repository without stylesheets runs nothing", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{
			"go.mod":                              "module example.com/x\n",
			"layouts/partials/x.html":             "",
			"_vendor/example.com/y/assets/y.scss": "",
		})
		log := fakeMigrator(t, "")

		if err := repo.MigrateSass(t.Context()); err != nil {
			t.Fatal(err)
		}

		if got := runs(t, log); got != nil {
			t.Errorf("sass-migrator ran %q", got)
		}
	})

	t.Run("a failure stops the migration", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{
			"go.mod":            "module example.com/x\n",
			"assets/css/x.scss": "",
		})
		log := fakeMigrator(t, `echo 'Error: expected ")".'; exit 1`)

		err := repo.MigrateSass(t.Context())

		execErr, ok := errors.AsType[ghrepo.ExecError](err)
		if !ok {
			t.Fatalf("got %v, want an ExecError", err)
		}

		if !strings.Contains(execErr.Out, `expected ")"`) {
			t.Errorf("the error holds %q, not the migrator's output", execErr.Out)
		}

		if got := runs(t, log); len(got) != 1 {
			t.Errorf("sass-migrator ran %q, want only the first migration", got)
		}
	})
}
