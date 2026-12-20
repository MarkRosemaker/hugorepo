package hugorepo

import (
	"errors"
	"testing"

	"github.com/MarkRosemaker/tmplkit"
)

// fakeGotmplfmt puts a fake gotmplfmt first on PATH that runs script on the
// template it reads.
func fakeGotmplfmt(t *testing.T, script string) {
	t.Helper()

	bin, _ := fakeTool(t, "gotmplfmt", script)
	onPath(t, bin)
}

// dedent stands in for gotmplfmt: it moves every line to the left margin.
const dedent = `sed 's/^ *//'`

func TestFormat(t *testing.T) {
	t.Run("templates are formatted", func(t *testing.T) {
		files := map[string]string{
			"go.mod":                               "module example.com/x\n",
			"layouts/partials/a.html":              "<ul>\n  <li>{{ .x }}</li>\n</ul>\n",
			"layouts/index.json":                   "{\n  \"a\": 1\n}\n",
			"exampleSite/go.mod":                   "module example.com/site\n",
			"exampleSite/layouts/a.xml":            "<a>\n  {{ .x }}\n</a>\n",
			"_vendor/example.com/y/go.mod":         "module example.com/y\n",
			"_vendor/example.com/y/layouts/b.html": "<p>\n  b\n</p>\n",
		}
		repo := newTestRepo(t, "module-x", files)
		fakeGotmplfmt(t, dedent)

		if err := repo.Format(t.Context()); err != nil {
			t.Fatal(err)
		}

		for name, want := range map[string]string{
			"layouts/partials/a.html":              "<ul>\n<li>{{ .x }}</li>\n</ul>\n",
			"layouts/index.json":                   files["layouts/index.json"],
			"exampleSite/layouts/a.xml":            "<a>\n{{ .x }}\n</a>\n",
			"_vendor/example.com/y/layouts/b.html": files["_vendor/example.com/y/layouts/b.html"],
		} {
			if got := readFile(t, repo, name); got != want {
				t.Errorf("%s is\n%s\nwant\n%s", name, got, want)
			}
		}
	})

	t.Run("a template formatting would render differently is left as it is", func(t *testing.T) {
		files := map[string]string{
			"go.mod":         "module example.com/x\n",
			"layouts/a.txt":  "a\n  b\n",
			"layouts/b.html": "<p>\n  a\n</p>\n",
		}
		repo := newTestRepo(t, "module-x", files)
		fakeGotmplfmt(t, dedent)

		err := repo.Format(t.Context())
		if oe, ok := errors.AsType[*tmplkit.OutputError](err); !ok || oe.Name != "layouts/a.txt" {
			t.Fatalf("got %v, want the output error of layouts/a.txt", err)
		}

		if got := readFile(t, repo, "layouts/a.txt"); got != files["layouts/a.txt"] {
			t.Errorf("layouts/a.txt is\n%s", got)
		}

		if got, want := readFile(t, repo, "layouts/b.html"), "<p>\na\n</p>\n"; got != want {
			t.Errorf("layouts/b.html is\n%s\nwant\n%s", got, want)
		}
	})

	for name, tc := range map[string]struct{ script, template string }{
		"a failing gotmplfmt fails Format":            {"exit 1", "<p></p>\n"},
		"a template that does not parse fails Format": {dedent, "{{ if }}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newTestRepo(t, "module-x", map[string]string{
				"go.mod":         "module example.com/x\n",
				"layouts/a.html": tc.template,
			})
			fakeGotmplfmt(t, tc.script)

			err := repo.Format(t.Context())
			if _, ok := errors.AsType[*tmplkit.OutputError](err); err == nil || ok {
				t.Fatalf("got %v, want an error other than an output error", err)
			}
		})
	}
}
