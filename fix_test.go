package hugorepo

import (
	"strings"
	"testing"
)

func TestFixText(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{
			"the site's language code",
			`<html lang="{{ .Site.LanguageCode | default "en" }}">`,
			`<html lang="{{ .Site.Language.Locale | default "en" }}">`,
		},
		{
			"read through site, $ and a page",
			`{{ $p := . }}{{ site.LanguageCode }} {{ $.Site.LanguageCode }} {{ $p.Site.LanguageCode }} {{ .Page.Site.LanguageCode }}`,
			`{{ $p := . }}{{ site.Language.Locale }} {{ $.Site.Language.Locale }} {{ $p.Site.Language.Locale }} {{ .Page.Site.Language.Locale }}`,
		},
		{
			"a language's fields",
			`{{ .Language.LanguageCode }} {{ .Language.LanguageDirection }} {{ site.Language.LanguageName }}`,
			`{{ .Language.Locale }} {{ .Language.Direction }} {{ site.Language.Label }}`,
		},
		{
			"the site's author, and fields read from it",
			`{{ with .Site.Author.email }}{{ . }}{{ with $.Site.Author.name }} ({{ . }}){{ end }}{{ end }}`,
			`{{ with .Site.Params.author.email }}{{ . }}{{ with $.Site.Params.author.name }} ({{ . }}){{ end }}{{ end }}`,
		},
		{
			"data, wherever the site came from",
			`{{ range $k, $v := site.Data.ai.extensions }}{{ end }}{{ $.Site.Data.links }}{{ .Page.Site.Data }}`,
			`{{ range $k, $v := hugo.Data.ai.extensions }}{{ end }}{{ hugo.Data.links }}{{ hugo.Data }}`,
		},
		{
			"whether Hugo is serving, wherever the site came from",
			`{{ if site.IsServer }}{{ end }}{{ if and .X $.Site.IsServer }}{{ end }}{{ .Page.Site.IsServer }}{{ .Other.IsServer }}`,
			`{{ if hugo.IsServer }}{{ end }}{{ if and .X hugo.IsServer }}{{ end }}{{ hugo.IsServer }}{{ .Other.IsServer }}`,
		},
		{
			"the sites of a site or a page",
			`{{ range site.Sites }}{{ end }}{{ .Site.Sites }}{{ .Page.Sites }}`,
			`{{ range hugo.Sites }}{{ end }}{{ hugo.Sites }}{{ hugo.Sites }}`,
		},
		{
			"inside definitions, branches, calls and parentheses",
			`{{ define "x" }}{{ if .Site.LanguageCode }}{{ else if .Language.LanguageCode }}{{ else }}{{ template "y" site.LanguageCode }}{{ end }}{{ end }}` +
				`{{- with index site.Data.giphy $.ID -}}{{ (index (.Site.Data) "x") }}{{- end -}}`,
			`{{ define "x" }}{{ if .Site.Language.Locale }}{{ else if .Language.Locale }}{{ else }}{{ template "y" site.Language.Locale }}{{ end }}{{ end }}` +
				`{{- with index hugo.Data.giphy $.ID -}}{{ (index (hugo.Data) "x") }}{{- end -}}`,
		},
		{
			"the same field on anything else",
			`{{ $m := . }}{{ $js := . }}{{ $m.Data }}{{ $js.Data.Integrity }}{{ .LanguageCode }}{{ .Author }}`,
			`{{ $m := . }}{{ $js := . }}{{ $m.Data }}{{ $js.Data.Integrity }}{{ .LanguageCode }}{{ .Author }}`,
		},
		{
			"text, strings and comments",
			`<p>.Site.Data</p>{{ "site.Data" }}{{/* .Site.LanguageCode */}}{{ printf ".Site.Author" }}`,
			`<p>.Site.Data</p>{{ "site.Data" }}{{/* .Site.LanguageCode */}}{{ printf ".Site.Author" }}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fixText("t.html", tc.in)
			if err != nil {
				t.Fatal(err)
			}

			if got != tc.want {
				t.Errorf("got\n  %s\nwant\n  %s", got, tc.want)
			}

			// A repair runs again on what it repaired, and must find nothing.
			if again, err := fixText("t.html", got); err != nil || again != got {
				t.Errorf("a second run made\n  %s\n(%v)", again, err)
			}
		})
	}
}

func TestFix(t *testing.T) {
	const (
		baseof  = `<html lang="{{ .Site.LanguageCode | default "en" }}">` + "\n"
		fixed   = `<html lang="{{ .Site.Language.Locale | default "en" }}">` + "\n"
		vendor  = "github.com/x/module-y/layouts/partials/a.html"
		healthy = "{{ hugo.Data.links }}\n"
	)

	t.Run("the repository and its example site", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{
			"go.mod":                                   "module example.com/module-x\n",
			"layouts/partials/a.html":                  "{{ with site.Data.links }}{{ . }}{{ end }}\n",
			"layouts/partials/b.html":                  healthy,
			"layouts/node_modules/c.html":              baseof,
			"_vendor/" + vendor:                        baseof,
			"exampleSite/go.mod":                       "module example.com/module-x/exampleSite\n",
			"exampleSite/layouts/_default/baseof.html": baseof,
			"exampleSite/_vendor/" + vendor:            baseof,
		})

		if err := repo.Fix(); err != nil {
			t.Fatal(err)
		}

		for name, want := range map[string]string{
			"layouts/partials/a.html":                  "{{ with hugo.Data.links }}{{ . }}{{ end }}\n",
			"layouts/partials/b.html":                  healthy,
			"layouts/node_modules/c.html":              baseof,
			"_vendor/" + vendor:                        baseof,
			"exampleSite/layouts/_default/baseof.html": fixed,
			"exampleSite/_vendor/" + vendor:            baseof,
		} {
			if got := readFile(t, repo, name); got != want {
				t.Errorf("%s:\n  %q\nwant\n  %q", name, got, want)
			}
		}
	})

	t.Run("a project without layouts", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{
			"go.mod":             "module example.com/module-x\n",
			"assets/a.css":       "",
			"exampleSite/go.mod": "module example.com/module-x/exampleSite\n",
		})

		if err := repo.Fix(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a template that does not parse", func(t *testing.T) {
		repo := newTestRepo(t, "module-x", map[string]string{
			"go.mod":               "module example.com/module-x\n",
			"layouts/broken.html":  "{{ if .Site.LanguageCode }}\n",
			"layouts/healthy.html": baseof,
		})

		err := repo.Fix()
		if err == nil || !strings.Contains(err.Error(), "layouts/broken.html") {
			t.Fatalf("got %v, want the template's parse error", err)
		}
	})
}
