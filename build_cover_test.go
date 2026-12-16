package hugorepo

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"strings"
	"testing"

	"github.com/MarkRosemaker/ghrepo"
	"github.com/spf13/afero"
)

// fakeBuild stands in for a Hugo build of the project --source names. Like
// a real one it writes into the project: a lock file, hugo_stats.json, and a
// template it touches. With --printUnusedTemplates, it warns of templates in
// the wording of Hugo v0.172 and v0.140; the strict build fails without the
// hugo_stats.json the first build writes.
const fakeBuild = `
src=
strict=
unused=
while [ $# -gt 0 ]; do
	case "$1" in
	--source) src=$2; shift ;;
	--panicOnWarning) strict=1 ;;
	--printUnusedTemplates) unused=1 ;;
	esac
	shift
done
root=$(dirname "$src")
touch "$src/.hugo_build.lock"
echo touched >> "$root/layouts/partials/used.html"
if [ -n "$unused" ]; then
	echo 'WARN  Template /_partials/unused.html is unused, source "'"$root"'/layouts/partials/unused.html"'
	echo "WARN  Template partials/old.html is unused, source file $root/layouts/partials/old.html"
	echo 'WARN  Template /single.html is unused, source "'"$src"'/layouts/_default/single.html"'
	echo 'WARN  Template /_partials/x.html is unused, source "'"$root"'/_vendor/example.com/x/layouts/partials/x.html"'
	echo '{}' > "$src/hugo_stats.json"
	exit 0
fi
[ -f "$src/hugo_stats.json" ] || { echo 'ERROR no hugo_stats.json'; exit 1; }
`

// moduleFiles is a module with three templates of its own, an example site
// with one, and a vendored module with another.
var moduleFiles = map[string]string{
	"go.mod":                                        "module example.com/module-x\n",
	"layouts/partials/used.html":                    "used",
	"layouts/partials/unused.html":                  "unused",
	"layouts/partials/old.html":                     "old",
	"_vendor/example.com/x/layouts/partials/x.html": "x",
	"exampleSite/go.mod":                            "module example.com/module-x/exampleSite\n",
	"exampleSite/layouts/_default/single.html":      "single",
}

func TestBuildCover(t *testing.T) {
	t.Run("the share of the module's own templates used", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", moduleFiles)

		bin, log := fakeTool(t, "hugo", fakeBuild)
		repo.Hugo = bin

		before := snapshot(t, repo)

		cov, err := repo.BuildCover(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		// unused.html and old.html of three; the example site's and the
		// vendored module's templates are not the module's.
		if cov != 33.3 {
			t.Errorf("coverage = %v, want 33.3", cov)
		}

		if after := snapshot(t, repo); !maps.Equal(after, before) {
			t.Errorf("the build changed the repository:\nbefore %v\nafter  %v", before, after)
		}

		runs := calls(t, log)
		if len(runs) != 2 {
			t.Fatalf("hugo ran %d times, want 2: %q", len(runs), runs)
		}

		first, strict := runs[0], runs[1]

		if !strings.Contains(first, "--printUnusedTemplates") || strings.Contains(first, "--panicOnWarning") {
			t.Errorf("first build = %q, want one listing unused templates and not strict", first)
		}

		for _, flag := range []string{"--panicOnWarning", "--printI18nWarnings", "--printPathWarnings", "--gc", "--minify"} {
			if !strings.Contains(strict, flag) {
				t.Errorf("strict build = %q, want %s", strict, flag)
			}
		}

		if strings.Contains(strict, "--printUnusedTemplates") {
			t.Errorf("strict build = %q, which would fail at the first unused template", strict)
		}
	})

	t.Run("a failed build reports its warnings and errors only", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", moduleFiles)

		repo.Hugo, _ = fakeTool(t, "hugo", `
case "$*" in *--panicOnWarning*)
	echo 'Start building sites …'
	echo 'INFO  build:  step process duration 268µs'
	echo 'WARN  deprecated: .Site.LanguageCode was deprecated in Hugo v0.158.0.'
	echo 'ERROR error building site: render: failed to render pages'
	echo 'Total in 29 ms'
	exit 1
esac
`)

		_, err := repo.BuildCover(t.Context())

		execErr, ok := errors.AsType[ghrepo.ExecError](err)
		if !ok {
			t.Fatalf("err = %v, want a ghrepo.ExecError", err)
		}

		want := "WARN  deprecated: .Site.LanguageCode was deprecated in Hugo v0.158.0.\n" +
			"ERROR error building site: render: failed to render pages"
		if execErr.Out != want {
			t.Errorf("output =\n%s\nwant\n%s", execErr.Out, want)
		}
	})

	t.Run("an example site that vendors the module builds the module", func(t *testing.T) {
		files := maps.Clone(moduleFiles)
		files["exampleSite/_vendor/example.com/module-x/layouts/partials/unused.html"] = "stale"

		repo := newTestRepo(t, "module-x", files)

		// Hugo reports what it builds from: the vendored copy, unless told to
		// ignore it.
		bin, log := fakeTool(t, "hugo", `
src=
own=
while [ $# -gt 0 ]; do
	case "$1" in
	--source) src=$2; shift ;;
	--ignoreVendorPaths) [ "$2" = example.com/module-x ] && own=1; shift ;;
	esac
	shift
done
root=$(dirname "$src")
if [ -n "$own" ]; then
	echo "WARN  Template /_partials/unused.html is unused, source \"$root/layouts/partials/unused.html\""
else
	echo "WARN  Template /_partials/unused.html is unused, source \"$src/_vendor/example.com/module-x/layouts/partials/unused.html\""
fi
`)
		repo.Hugo = bin

		cov, err := repo.BuildCover(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		// unused.html of the module's three.
		if cov != 66.7 {
			t.Errorf("coverage = %v, want 66.7", cov)
		}

		for _, run := range calls(t, log) {
			if !strings.Contains(run, "--ignoreVendorPaths example.com/module-x") {
				t.Errorf("hugo ran %q, building the vendored copy of the module", run)
			}
		}
	})

	t.Run("no example site", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{"layouts/partials/x.html": "x"})

		bin, log := fakeTool(t, "hugo", "")
		repo.Hugo = bin

		if cov, err := repo.BuildCover(t.Context()); err != nil || cov != 0 {
			t.Errorf("BuildCover() = %v, %v; want 0, nil", cov, err)
		}

		if runs := calls(t, log); len(runs) != 0 {
			t.Errorf("hugo ran with nothing to build: %q", runs)
		}
	})

	t.Run("no templates", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{
			"assets/x.scss":      "",
			"exampleSite/go.mod": "module example.com/module-x/exampleSite\n",
		})

		bin, log := fakeTool(t, "hugo", "")
		repo.Hugo = bin

		if cov, err := repo.BuildCover(t.Context()); err != nil || cov != 100 {
			t.Errorf("BuildCover() = %v, %v; want 100, nil", cov, err)
		}

		// Without a go.mod there is no module to keep from the vendored copies.
		for _, run := range calls(t, log) {
			if strings.Contains(run, "--ignoreVendorPaths") {
				t.Errorf("hugo ran %q, ignoring vendored copies of no module", run)
			}
		}
	})
}

func TestBuildCoverInstallsNpmPackages(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files []string
		want  string
	}{
		{"as locked", []string{"package.json", "package-lock.json"}, "ci"},
		{"without a lock", []string{"package.json"}, "install"},
		{"none listed", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := maps.Clone(moduleFiles)
			for _, f := range tc.files {
				files["exampleSite/"+f] = "{}"
			}

			repo := newTestRepo(t, "module-x", files)
			repo.Hugo, _ = fakeTool(t, "hugo", "")

			npm, log := fakeTool(t, "npm", "")
			onPath(t, npm)

			if _, err := repo.BuildCover(t.Context()); err != nil {
				t.Fatal(err)
			}

			runs := calls(t, log)

			if tc.want == "" {
				if len(runs) != 0 {
					t.Errorf("npm ran with no packages listed: %q", runs)
				}

				return
			}

			if len(runs) != 1 || !strings.HasPrefix(runs[0], tc.want+" --prefix ") ||
				!strings.HasSuffix(runs[0], "/exampleSite --no-audit --no-fund") {
				t.Errorf("npm ran %q, want %s in the copy's example site", runs, tc.want)
			}

			// The clone is at <base>/test/module-x.
			if strings.Contains(runs[0], "/test/module-x/") {
				t.Errorf("npm ran in the repository: %q", runs)
			}
		})
	}
}

// snapshot returns every file of the repository but git's, with its content.
func snapshot(t *testing.T, fsys afero.Fs) map[string]string {
	t.Helper()

	files := map[string]string{}

	if err := afero.Walk(fsys, ".", func(name string, info fs.FileInfo, err error) error {
		switch {
		case err != nil:
			return err
		case info.IsDir() && info.Name() == ".git":
			return fs.SkipDir
		case !info.IsDir():
			files[name] = readFile(t, fsys, name)
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if len(files) == 0 {
		t.Fatal("no files to compare")
	}

	return files
}

// bareCheckout reports a failed command as os/exec does: the output, beside an
// error that holds none of it.
type bareCheckout struct {
	Checkout

	out string
}

func (c bareCheckout) ExecCommand(context.Context, string, ...string) ([]byte, error) {
	return []byte(c.out), errors.New("exit status 1")
}

// TestBuildCoverKeepsTheOutputOfABareFailure: a checkout that is not ghrepo's
// still has its failed build's warnings reported.
func TestBuildCoverKeepsTheOutputOfABareFailure(t *testing.T) {
	repo := newTestRepo(t, "module-x", moduleFiles)
	repo.Checkout = bareCheckout{Checkout: repo.Checkout, out: "INFO  step\nWARN  deprecated\nTotal in 1 ms\n"}

	_, err := repo.BuildCover(t.Context())

	execErr, ok := errors.AsType[ghrepo.ExecError](err)
	if !ok {
		t.Fatalf("err = %v, want a ghrepo.ExecError", err)
	}

	if execErr.Out != "WARN  deprecated" || !strings.HasPrefix(execErr.Cmd, "hugo ") {
		t.Errorf("err = %+v, want hugo's warning", execErr)
	}
}
