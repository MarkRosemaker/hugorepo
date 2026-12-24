package hugorepo

import (
	"maps"
	"strings"
	"testing"
)

// TestFixConfig: Fix rewrites the settings Hugo deprecated in every YAML file
// of every project's configuration, in every environment: a key to the one
// in its place, keeping its comments, into a mapping where it moves under
// one, to each format it splits into, as the value the new key takes, and
// not over a value set already. A file with nothing deprecated keeps its
// bytes, and a setting in its current form is left alone.
func TestFixConfig(t *testing.T) {
	untouched := map[string]string{
		"exampleSite/config/_default/params.yaml": "author:    Jane   # odd\nlanguageCode: en\n",
		"exampleSite/config/_default/minify.yaml": "minifyOutput: true\n",
		"exampleSite/config/staging/hugo.yaml":    "minify:\n    minifyOutput: true\n",
	}

	files := map[string]string{
		"go.mod":             "module example.com/module-x\n",
		"exampleSite/go.mod": "module example.com/module-x/exampleSite\n",
		"hugo.yml":           "minify: true\n",
		"exampleSite/hugo.yaml": `# The site's title.
title: Example
# The language, as Hugo had it.
languageCode: en-us # by locale now
minifyOutput: true
cleanDestinationDir: false
markup:
  goldmark:
    renderHooks:
      image:
        enableDefault: true
      link:
        enableDefault: false
imaging:
  quality: 80 # good enough
  hint: photo
  resampleFilter: CatmullRom
`,
		"exampleSite/config/_default/languages.yaml": "en:\n  languageName: English\n  languageCode: en-US\n  weight: 1\n" +
			"de:\n  languageName: Deutsch\n  label: Deutsch (set)\n  languageDirection: ltr\n",
		"exampleSite/config/_default/imaging.yaml": "compression: lossless\n",
		"exampleSite/config/production/hugo.yaml":  "disableDefaultLanguageRedirect: true\n",
	}
	maps.Copy(files, untouched)

	repo := newTestRepo(t, "module-x", files)

	if err := repo.Fix(); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{
		"hugo.yml": "minify:\n  minifyOutput: true\n",
		"exampleSite/hugo.yaml": `# The site's title.
title: Example
# The language, as Hugo had it.
locale: en-us # by locale now
minify:
  minifyOutput: true
build:
  cleanDestinationDir:
    enable: false
markup:
  goldmark:
    renderHooks:
      image:
        useEmbedded: fallback
      link:
        useEmbedded: never
imaging:
  jpeg:
    quality: 80 # good enough
  webp:
    quality: 80 # good enough
    hint: photo
  avif:
    quality: 80 # good enough
    hint: photo
  resampleFilter: CatmullRom
`,
		"exampleSite/config/_default/languages.yaml": "en:\n  label: English\n  locale: en-US\n  weight: 1\n" +
			"de:\n  label: Deutsch (set)\n  direction: ltr\n",
		"exampleSite/config/_default/imaging.yaml": "webp:\n  compression: lossless\navif:\n  compression: lossless\n",
		"exampleSite/config/production/hugo.yaml":  "disableDefaultSiteRedirect: true\n",
	} {
		if got := readFile(t, repo, name); got != want {
			t.Errorf("%s =\n%s\nwant\n%s", name, got, want)
		}
	}

	for name, want := range untouched {
		if got := readFile(t, repo, name); got != want {
			t.Errorf("%s changed to\n%s", name, got)
		}
	}
}

// TestFixConfigLeavesWhatItCannotRewrite: a deprecated setting in TOML or
// JSON, one Hugo names no direct replacement for, and one whose value the new
// setting cannot take, fail Fix, each named with what to use, and their files
// keep their bytes. The YAML it can rewrite it rewrites all the same.
func TestFixConfigLeavesWhatItCannotRewrite(t *testing.T) {
	left := map[string]string{
		"exampleSite/hugo.toml":                      "languageCode = 'en-us'\n",
		"exampleSite/config/_default/languages.json": `{"en": {"languageName": "English"}}`,
		"exampleSite/config/_default/imaging.yaml":   "exif:\n  disableDate: true\n",
		"exampleSite/config/_default/markup.yaml":    "goldmark:\n  renderHooks:\n    link:\n      enableDefault: maybe\n",
		"exampleSite/config/_default/somewhere.json": `{"languageCode": "en"}`,
	}

	files := map[string]string{
		"go.mod":                "module example.com/module-x\n",
		"exampleSite/go.mod":    "module example.com/module-x/exampleSite\n",
		"exampleSite/hugo.yaml": "languageCode: en-us\n",
	}
	maps.Copy(files, left)

	repo := newTestRepo(t, "module-x", files)

	err := repo.Fix()
	if err == nil {
		t.Fatal("Fix() = nil, want the settings it left")
	}

	for _, want := range []string{
		"exampleSite/hugo.toml: languageCode is deprecated: use locale; Fix rewrites only YAML",
		"exampleSite/config/_default/languages.json: languages.en.languageName is deprecated: use languages.en.label; Fix rewrites only YAML",
		"exampleSite/config/_default/imaging.yaml: imaging.exif is deprecated: use imaging.meta, see https://gohugo.io/configuration/imaging/#meta",
		"exampleSite/config/_default/markup.yaml: markup.goldmark.renderHooks.link.enableDefault is deprecated: use markup.goldmark.renderHooks.link.useEmbedded",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Fix() = %v, want it to say %q", err, want)
		}
	}

	if strings.Contains(err.Error(), "somewhere.json") {
		t.Errorf("Fix() = %v, naming a setting outside the one its file holds", err)
	}

	for name, want := range left {
		if got := readFile(t, repo, name); got != want {
			t.Errorf("%s changed to\n%s", name, got)
		}
	}

	if got := readFile(t, repo, "exampleSite/hugo.yaml"); got != "locale: en-us\n" {
		t.Errorf("exampleSite/hugo.yaml = %q, want it rewritten", got)
	}
}
