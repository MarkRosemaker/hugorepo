package hugorepo

import (
	"slices"
	"strings"
	"testing"
)

func TestUpdateDependencies(t *testing.T) {
	const (
		rootMod = `module example.com/module-x

go 1.23.2

require example.com/dep v0.1.0 // indirect
`
		siteMod = `module example.com/module-x/exampleSite

go 1.23.2

replace example.com/module-x => ../

require (
	example.com/module-x v0.0.0-00010101000000-000000000000 // indirect
	example.com/other v0.1.0 // indirect
)
`
	)

	// What hugo mod get -u ./... does: every require moves, the replaced
	// one to the module's latest commit.
	const bump = `
case "$*" in "mod get -u ./...")
	for f in go.mod exampleSite/go.mod; do
		sed -e 's/v0.0.0-00010101000000-000000000000/v0.0.0-20261210000000-abcdefabcdef/' \
			-e 's/v0.1.0/v0.2.0/' "$f" > "$f.new" && mv "$f.new" "$f"
	done
esac
`

	t.Run("everything moves but the local replacement", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{
			"go.mod":              rootMod,
			"_vendor/modules.txt": "",
			"exampleSite/go.mod":  siteMod,
		})

		bin, log := fakeTool(t, "hugo", bump)
		repo.Hugo = bin

		if err := repo.UpdateDependencies(t.Context()); err != nil {
			t.Fatal(err)
		}

		if got := readFile(t, repo, "go.mod"); !strings.Contains(got, "example.com/dep v0.2.0 // indirect") {
			t.Errorf("the module's own require did not move:\n%s", got)
		}

		site := readFile(t, repo, "exampleSite/go.mod")
		if !strings.Contains(site, "example.com/other v0.2.0 // indirect") {
			t.Errorf("the example site's require did not move:\n%s", site)
		}

		if !strings.Contains(site, "example.com/module-x v0.0.0-00010101000000-000000000000 // indirect") {
			t.Errorf("the require replaced with ../ moved:\n%s", site)
		}

		// Tidied each, and vendored only the project that vendors.
		want := []string{
			"mod get -u ./...",
			"mod tidy --source exampleSite",
			"mod tidy --source .",
			"mod vendor --source . --ignoreVendorPaths **",
		}
		if got := calls(t, log); !slices.Equal(got, want) {
			t.Errorf("hugo ran\n  %q\nwant\n  %q", got, want)
		}
	})

	t.Run("a go.mod nothing moved in is left as it was", func(t *testing.T) {
		// Not as modfile would format it, so a rewrite would show.
		unformatted := strings.Replace(siteMod, "go 1.23.2", "go   1.23.2", 1)

		repo := newTestRepo(t, "module-x", map[string]string{
			"go.mod":             rootMod,
			"exampleSite/go.mod": unformatted,
		})

		repo.Hugo, _ = fakeTool(t, "hugo", "")

		if err := repo.UpdateDependencies(t.Context()); err != nil {
			t.Fatal(err)
		}

		if got := readFile(t, repo, "exampleSite/go.mod"); got != unformatted {
			t.Errorf("exampleSite/go.mod was rewritten:\n%s", got)
		}
	})

	t.Run("npm locks move in the projects that have one", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{
			"go.mod":                        rootMod,
			"package.json":                  "{}",
			"exampleSite/go.mod":            siteMod,
			"exampleSite/package.json":      "{}",
			"exampleSite/package-lock.json": "{}",
		})

		repo.Hugo, _ = fakeTool(t, "hugo", "")
		npm, log := fakeTool(t, "npm", "")
		onPath(t, npm)

		if err := repo.UpdateDependencies(t.Context()); err != nil {
			t.Fatal(err)
		}

		want := []string{"update --package-lock-only --prefix exampleSite --no-audit --no-fund"}
		if got := calls(t, log); !slices.Equal(got, want) {
			t.Errorf("npm ran\n  %q\nwant\n  %q", got, want)
		}
	})

	t.Run("an npm failure stops the update", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{
			"go.mod":            rootMod,
			"package-lock.json": "{}",
		})

		repo.Hugo, _ = fakeTool(t, "hugo", "")
		npm, _ := fakeTool(t, "npm", "echo 'ETARGET No matching version'; exit 1\n")
		onPath(t, npm)

		err := repo.UpdateDependencies(t.Context())
		if err == nil || !strings.Contains(err.Error(), "ETARGET") {
			t.Errorf("err = %v, want npm's output", err)
		}
	})

	t.Run("a failure stops the update", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{"go.mod": rootMod})

		bin, log := fakeTool(t, "hugo", "echo 'could not read Username'; exit 1\n")
		repo.Hugo = bin

		err := repo.UpdateDependencies(t.Context())
		if err == nil || !strings.Contains(err.Error(), "could not read Username") {
			t.Errorf("err = %v, want hugo's output", err)
		}

		if got := calls(t, log); len(got) != 1 {
			t.Errorf("hugo ran %q after it failed", got)
		}
	})
}
