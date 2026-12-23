package hugorepo

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLint(t *testing.T) {
	t.Run("the templates of the repository and its example site", func(t *testing.T) {
		files := maps.Clone(vetFiles)
		files["layouts/_partials/good.html"] = "{{/* good says hi. */}}hi"
		files["layouts/_partials/bad.html"] = "\n{{/* Says hi. */}}hi"
		files["layouts/_markup/render-link.html"] = "{{ .Text }}"
		files["exampleSite/layouts/_partials/site.html"] = "site"

		repo, outside, _ := vetRepo(t, files, fakeMounts)

		problems, err := repo.Lint(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, p := range problems {
			got = append(got, p.Check+": "+p.String())
		}

		// Neither the partials of example.com/y nor the repository's again, as the example site imports them.
		want := []string{
			"doc: " + filepath.Join(outside, "x.html") + ":1: partial outside/x has no contract: start it with a comment whose first word is outside/x",
			"doc: exampleSite/layouts/_partials/site.html:1: partial site has no contract: start it with a comment whose first word is site",
			"doc: layouts/_markup/render-link.html:1: render hook render-link has no contract: start it with a comment whose first word is render-link",
			"doc: layouts/_partials/bad.html:2: partial bad starts with a comment that is no contract: its first word must be bad",
			"doc: layouts/_partials/own.html:1: partial own has no contract: start it with a comment whose first word is own",
			"doc: templates/_partials/extra.html:1: partial extra has no contract: start it with a comment whose first word is extra",
		}
		if !slices.Equal(got, want) {
			t.Errorf("Lint reported\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("a template that does not parse", func(t *testing.T) {
		repo, _, _ := vetRepo(t, map[string]string{
			"go.mod":                     "module example.com/module-x\n",
			"layouts/_partials/own.html": "{{ end }}",
		}, fakeMounts)

		if _, err := repo.Lint(t.Context()); err == nil || !strings.Contains(err.Error(), "own.html") {
			t.Fatalf("Lint returned %v, want an error naming own.html", err)
		}
	})
}
