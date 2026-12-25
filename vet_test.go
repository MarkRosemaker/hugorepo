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

// fakeMounts stands in for hugo config mounts. Unless --quiet, it says it
// is collecting modules, as Hugo does where it downloads one, on stdout and
// stderr alike. It lists the project --source names, then the modules it
// imports: the repository itself for the example
// site, and example.com/y from _vendor, which mounts a folder and a file into
// layouts and a folder elsewhere. $OUTSIDE is a folder the project mounts from
// outside the repository. Its two mounts in layouts both hold own.html, of
// which Hugo takes the first. The project mounts content as theme-docsy's
// example site does, content/no a second time, and de for another language,
// whose pages have the same paths as content's.
const fakeMounts = `
src=
quiet=
while [ $# -gt 0 ]; do
	case "$1" in
	--source) src=$2; shift ;;
	--quiet) quiet=1 ;;
	esac
	shift
done
if [ -z "$quiet" ]; then
	echo 'hugo: downloading modules …'
	echo 'hugo: collected modules in 1 ms' >&2
fi
root=$(pwd -P)
y='{"path":"example.com/y","dir":"'$root'/_vendor/example.com/y/","mounts":[
	{"source":"layouts","target":"layouts"},
	{"source":"hooks","target":"layouts/_partials/hooks"},
	{"source":"one.html","target":"layouts/_partials/one.html"},
	{"source":"assets","target":"assets"}]}'
case "$src" in
.)
	echo '{"path":"project","dir":"'$root'","mounts":[
		{"source":"layouts","target":"layouts"},
		{"source":"templates","target":"layouts"},
		{"source":"'$OUTSIDE'","target":"layouts/_partials/outside"},
		{"source":"other","target":"layoutsx"},
		{"source":"content","target":"content"},
		{"source":"content/no","target":"content","sites":{"matrix":{"languages":["no"]}}},
		{"source":"de","target":"content"}]}'
	echo "$y" ;;
exampleSite)
	echo '{"path":"example.com/module-x/exampleSite","dir":"'$root'/exampleSite","mounts":[
		{"source":"missing","target":"layouts"},
		{"source":"layouts","target":"layouts"},
		{"source":"content","target":"content"}]}'
	echo '{"path":"example.com/module-x","dir":"'$root'/","mounts":[{"source":"layouts","target":"layouts"}]}'
	echo "$y" ;;
esac
`

var vetFiles = map[string]string{
	"go.mod": "module example.com/module-x\n",
	"layouts/home.html": `{{ partial "own.html" . }}{{ partial "imported.html" . }}{{ partial "hooks/head.html" . }}` +
		`{{ partial "one.html" . }}{{ partial "outside/x.html" . }}` + "\n" +
		`{{ partial "gone.html" . }}{{ partial "asset.html" . }}`,
	"layouts/_partials/own.html":                            "own",
	"templates/_partials/extra.html":                        "{{ fooBar }}",
	"templates/_partials/own.html":                          "{{ behindTheFirst }}",
	"other/_partials/gone.html":                             "gone",
	"other/x.html":                                          "{{ other }}",
	"content/x.html":                                        "{{ content }}",
	"layouts/_shortcodes/note.html":                         "{{/* note notes.\n\n0 kind string\n*/}}{{ .Get 0 }}{{ .Get \"kind\" }}",
	"content/_index.md":                                     "x {{< note 1 >}}",
	"content/no/_index.md":                                  "x\n{{< note >}}",
	"de/_index.md":                                          "x {{< note nope=\"a\" >}}",
	"exampleSite/content/_index.md":                         "---\ntitle: x\n---\n{{< note kind=\"a\" >}}x{{< /note >}}",
	"_vendor/example.com/y/layouts/_partials/imported.html": "imported",
	"_vendor/example.com/y/hooks/head.html":                 "head",
	"_vendor/example.com/y/one.html":                        "one",
	"_vendor/example.com/y/assets/_partials/asset.html":     "asset",
	"exampleSite/go.mod":                                    "module example.com/module-x/exampleSite\n",
	"exampleSite/layouts/index.html":                        "{{ partial \"own.html\" . }}\n{{ partial \"missing.html\" . }}",
}

// vetRepo returns a repository holding files, with a fake hugo listing its
// mounts, and the folder the project mounts from outside it.
func vetRepo(t *testing.T, files map[string]string, script string) (Repository, string, string) {
	t.Helper()

	repo := newTestRepo(t, "module-x", files)

	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "x.html"), []byte("{{ barFoo }}"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("OUTSIDE", outside)

	bin, log := fakeTool(t, "hugo", script)
	repo.Hugo = bin

	return repo, outside, log
}

func TestVet(t *testing.T) {
	t.Run("the templates of the repository and its example site", func(t *testing.T) {
		repo, outside, log := vetRepo(t, vetFiles, fakeMounts)

		problems, err := repo.Vet(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, p := range problems {
			got = append(got, p.String())
		}

		want := []string{
			filepath.Join(outside, "x.html") + `:1: function "barFoo" is not defined`,
			`content/_index.md:1: shortcode "note" takes parameter "kind" as string, and is given the int 1: quote it`,
			`content/no/_index.md:2: shortcode "note" needs parameter "kind", string`,
			`de/_index.md:1: shortcode "note" has no parameter "nope"`,
			`de/_index.md:1: shortcode "note" needs parameter "kind", string`,
			`exampleSite/content/_index.md:4: shortcode "note" takes nothing between its tags, and is closed`,
			`exampleSite/layouts/index.html:2: partial "missing.html" is defined neither here, in a module imported, nor by Hugo`,
			`layouts/home.html:2: partial "asset.html" is defined neither here, in a module imported, nor by Hugo`,
			`layouts/home.html:2: partial "gone.html" is defined neither here, in a module imported, nor by Hugo`,
			`templates/_partials/extra.html:1: function "fooBar" is not defined`,
		}
		if !slices.Equal(got, want) {
			t.Errorf("Vet reported\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}

		// The example site takes the module from the repository, not from a copy it vendors.
		wantCalls := []string{
			"config mounts --source exampleSite --quiet --logLevel error --ignoreVendorPaths example.com/module-x",
			"config mounts --source . --quiet --logLevel error --ignoreVendorPaths example.com/module-x",
		}
		if got := calls(t, log); !slices.Equal(got, wantCalls) {
			t.Errorf("hugo ran\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantCalls, "\n"))
		}
	})

	t.Run("a repository with no module path", func(t *testing.T) {
		repo, _, log := vetRepo(t, map[string]string{"go.mod": "\n"}, fakeMounts)

		if _, err := repo.Vet(t.Context()); err != nil {
			t.Fatal(err)
		}

		if got, want := calls(t, log), []string{"config mounts --source . --quiet --logLevel error"}; !slices.Equal(got, want) {
			t.Errorf("hugo ran %q, want %q", got, want)
		}
	})

	for _, tc := range []struct {
		name   string
		files  map[string]string
		script string
		want   string
	}{
		{"Hugo fails", vetFiles, "echo 'ERROR no such module' && exit 1", "no such module"},
		{"Hugo lists something other than modules", vetFiles, "echo nope", "reading hugo config mounts of exampleSite: invalid character"},
		{"Hugo lists no module", vetFiles, "", "hugo config mounts listed no module for exampleSite"},
		{"a template that does not parse", map[string]string{
			"go.mod":            "module example.com/module-x\n",
			"layouts/home.html": "{{ end }}",
		}, fakeMounts, "home.html"},
		{"a mounted file that cannot be read", vetFiles, fakeMounts + `[ -e "$OUTSIDE/dir.html" ] || ln -s . "$OUTSIDE/dir.html"`, "dir.html: is a directory"},
		{"a page that cannot be read", vetFiles, fakeMounts + `[ -e content/dir.md ] || ln -s . content/dir.md`, "dir.md: is a directory"},
		{"a go.mod that cannot be read", map[string]string{"go.mod/x": "x"}, fakeMounts, "go.mod: is a directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, _, _ := vetRepo(t, tc.files, tc.script)

			_, err := repo.Vet(t.Context())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Vet returned %v, want an error naming %q", err, tc.want)
			}
		})
	}

	t.Run("a failed Hugo is an ExecError", func(t *testing.T) {
		repo, _, _ := vetRepo(t, vetFiles, "exit 1")

		if _, err := repo.Vet(t.Context()); !isExecError(err) {
			t.Errorf("Vet returned %v, want a ghrepo.ExecError", err)
		}
	})
}

func isExecError(err error) bool {
	_, ok := errors.AsType[ghrepo.ExecError](err)

	return ok
}
