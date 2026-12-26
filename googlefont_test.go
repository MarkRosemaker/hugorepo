package hugorepo

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/afero"
)

// fakeGoogleFonts answers as Google Fonts does for one family, Testa: upright
// at 400 and 700, from a file for each weight, and italic from 400 to 700,
// from one variable file for all its weights where asked for more than one,
// as Google serves a variable font.
type fakeGoogleFonts struct {
	*httptest.Server

	// downloads counts the font files served.
	downloads atomic.Int32

	// source replaces the source of each rule, and status the answer to a
	// request for a stylesheet, where set. missing makes every font file
	// not found.
	source  string
	status  int
	missing bool
}

// testaVariants are the variants Testa has, as the CSS API's family parameter
// gives them.
var testaVariants = []string{"0,400", "0,700", "1,400", "1,500", "1,600", "1,700"}

func newFakeGoogleFonts(t *testing.T, f *fakeGoogleFonts) (*fakeGoogleFonts, fontsAPI) {
	t.Helper()

	if f == nil {
		f = &fakeGoogleFonts{}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/css2", f.serveCSS)
	mux.HandleFunc("/s/", func(w http.ResponseWriter, r *http.Request) {
		if f.missing {
			http.NotFound(w, r)
			return
		}

		f.downloads.Add(1)

		_, _ = fmt.Fprintf(w, "font at %s", r.URL.Path)
	})

	f.Server = httptest.NewTLSServer(mux)
	t.Cleanup(f.Close)

	return f, fontsAPI{css: f.URL + "/css2", client: f.Client()}
}

func (f *fakeGoogleFonts) serveCSS(w http.ResponseWriter, r *http.Request) {
	if r.UserAgent() != browserAgent {
		http.Error(w, "an old browser gets TTF", http.StatusForbidden)
		return
	}

	if f.status != 0 {
		http.Error(w, "down", f.status)
		return
	}

	name, variants, _ := strings.Cut(r.URL.Query().Get("family"), ":ital,wght@")
	tuples := strings.Split(variants, ";")

	if name != "Testa" || slices.ContainsFunc(tuples, func(v string) bool { return !slices.Contains(testaVariants, v) }) {
		http.Error(w, "no such family or variant", http.StatusBadRequest)
		return
	}

	italics := 0

	for _, v := range tuples {
		if strings.HasPrefix(v, "1,") {
			italics++
		}
	}

	ranges := map[string]string{"latin-ext": "U+0100-024F", "latin": "U+0000-00FF"}

	// Google need not give a subset's faces in the stylesheet's order.
	slices.Reverse(tuples)

	for _, subset := range []string{"latin-ext", "latin"} {
		for _, v := range tuples {
			style, weight := "normal", v[2:]
			file := fmt.Sprintf("normal-%s-%s", subset, weight)

			if v[0] == '1' {
				style, file = "italic", fmt.Sprintf("italic-%s-%s", subset, weight)
				if italics > 1 {
					file = fmt.Sprintf("italic-%s-var", subset)
				}
			}

			src := fmt.Sprintf("url(%s/s/testa/v7/%s.woff2) format('woff2')", f.URL, file)
			if f.source != "" {
				src = f.source
			}

			_, _ = fmt.Fprintf(w, "/* %s */\n@font-face {\n  font-family: 'Testa';\n  font-style: %s;\n  font-weight: %s;\n"+
				"  src: %s;\n  unicode-range: %s;\n}\n", subset, style, weight, src, ranges[subset])
		}
	}
}

// fsCheckout is a checkout that holds files and runs no command.
type fsCheckout struct{ afero.Fs }

func (fsCheckout) ExecCommand(context.Context, string, ...string) ([]byte, error) {
	return nil, errors.New("no command runs here")
}

func newFontRepo(t *testing.T, api fontsAPI, files map[string]string) Repository {
	t.Helper()

	fsys := afero.NewMemMapFs()
	writeFiles(t, fsys, files)

	return Repository{Checkout: fsCheckout{fsys}, fonts: api}
}

const testaStylesheet = `{{/* Google Fonts' Testa v7, generated: do not edit. */}}
{{ $subsets := site.Params.FontSubsets | default (slice "latin") }}

{{ if in $subsets "latin-ext" }}
@font-face {
	font-family: 'Testa';
	font-style: normal;
	font-weight: 400;
	src: url('../fonts/testa-v7-latin-ext-normal-400.woff2') format('woff2');
	unicode-range: U+0100-024F;
}

@font-face {
	font-family: 'Testa';
	font-style: normal;
	font-weight: 700;
	src: url('../fonts/testa-v7-latin-ext-normal-700.woff2') format('woff2');
	unicode-range: U+0100-024F;
}

@font-face {
	font-family: 'Testa';
	font-style: italic;
	font-weight: 400 700;
	src: url('../fonts/testa-v7-latin-ext-italic-400-700.woff2') format('woff2');
	unicode-range: U+0100-024F;
}
{{ end }}

{{ if in $subsets "latin" }}
@font-face {
	font-family: 'Testa';
	font-style: normal;
	font-weight: 400;
	src: url('../fonts/testa-v7-latin-normal-400.woff2') format('woff2');
	unicode-range: U+0000-00FF;
}

@font-face {
	font-family: 'Testa';
	font-style: normal;
	font-weight: 700;
	src: url('../fonts/testa-v7-latin-normal-700.woff2') format('woff2');
	unicode-range: U+0000-00FF;
}

@font-face {
	font-family: 'Testa';
	font-style: italic;
	font-weight: 400 700;
	src: url('../fonts/testa-v7-latin-italic-400-700.woff2') format('woff2');
	unicode-range: U+0000-00FF;
}
{{ end }}
`

// TestUpdateGoogleFont: the module ends up with a file for each subset of
// each variant, one for all the weights of a variable font, and the
// stylesheet declaring them, by subset. Font files it no longer declares go,
// anything else in the folder stays.
func TestUpdateGoogleFont(t *testing.T) {
	t.Parallel()

	google, api := newFakeGoogleFonts(t, nil)
	repo := newFontRepo(t, api, map[string]string{
		"go.mod":                          "module example.com/font-google-testa\n",
		"assets/fonts/testa-v6-latin.eot": "old",
		"assets/fonts/testa-v6-latin.svg": "old",
		"assets/fonts/License.txt":        "OFL",
	})

	if err := repo.UpdateGoogleFont(t.Context(), "Testa"); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, repo, "assets/css/font-google-testa.css.tpl"); got != testaStylesheet {
		t.Errorf("the stylesheet:\n%s\nwant:\n%s", got, testaStylesheet)
	}

	fonts, err := afero.ReadDir(repo, fontsDir)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, f := range fonts {
		names = append(names, f.Name())
	}

	want := []string{
		"License.txt",
		"testa-v7-latin-ext-italic-400-700.woff2",
		"testa-v7-latin-ext-normal-400.woff2",
		"testa-v7-latin-ext-normal-700.woff2",
		"testa-v7-latin-italic-400-700.woff2",
		"testa-v7-latin-normal-400.woff2",
		"testa-v7-latin-normal-700.woff2",
	}
	if !slices.Equal(names, want) {
		t.Errorf("assets/fonts holds %q, want %q", names, want)
	}

	if got, want := readFile(t, repo, "assets/fonts/testa-v7-latin-italic-400-700.woff2"),
		"font at /s/testa/v7/italic-latin-var.woff2"; got != want {
		t.Errorf("the italic latin file holds %q, want %q", got, want)
	}

	if n := google.downloads.Load(); n != 6 {
		t.Errorf("%d files downloaded, want 6", n)
	}
}

// TestUpdateGoogleFontAgain: a second update downloads nothing, as the files
// are there, and leaves the stylesheet as it is.
func TestUpdateGoogleFontAgain(t *testing.T) {
	t.Parallel()

	google, api := newFakeGoogleFonts(t, nil)
	repo := newFontRepo(t, api, map[string]string{"go.mod": "module example.com/font-google-testa\n"})

	for range 2 {
		if err := repo.UpdateGoogleFont(t.Context(), "Testa"); err != nil {
			t.Fatal(err)
		}
	}

	if n := google.downloads.Load(); n != 6 {
		t.Errorf("%d files downloaded over two updates, want 6", n)
	}

	if got := readFile(t, repo, "assets/css/font-google-testa.css.tpl"); got != testaStylesheet {
		t.Errorf("the stylesheet after a second update:\n%s", got)
	}
}

// TestUpdateGoogleFontFails: an update that cannot do all of it fails, naming
// why, rather than write part of the font.
func TestUpdateGoogleFontFails(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, family string
		fake         *fakeGoogleFonts
		files        map[string]string
		want         string
	}{
		{
			name:   "unknown family",
			family: "Nonesuch",
			want:   `no family on Google Fonts is named "Nonesuch"`,
		},
		{
			name:   "a source that is not WOFF2",
			family: "Testa",
			fake:   &fakeGoogleFonts{source: "url(https://fonts.gstatic.com/s/testa/v7/x.ttf) format('truetype')"},
			want:   "is not one WOFF2 file",
		},
		{
			name:   "a file not where Google keeps one",
			family: "Testa",
			fake:   &fakeGoogleFonts{source: "url(https://example.com/testa.woff2) format('woff2')"},
			want:   "is not where Google keeps a font's file",
		},
		{
			name:   "Google down",
			family: "Testa",
			fake:   &fakeGoogleFonts{status: http.StatusServiceUnavailable},
			want:   "503 Service Unavailable",
		},
		{
			name:   "a file not found",
			family: "Testa",
			fake:   &fakeGoogleFonts{missing: true},
			want:   "404 Not Found",
		},
		{
			name:   "no go.mod",
			family: "Testa",
			files:  map[string]string{},
			want:   "a font module needs a go.mod",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, api := newFakeGoogleFonts(t, tc.fake)

			files := tc.files
			if files == nil {
				files = map[string]string{"go.mod": "module example.com/font-google-testa\n"}
			}

			repo := newFontRepo(t, api, files)

			err := repo.UpdateGoogleFont(t.Context(), tc.family)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error containing %q", err, tc.want)
			}

			if ok, _ := afero.Exists(repo, "assets/css/font-google-testa.css.tpl"); ok {
				t.Error("the stylesheet was written")
			}
		})
	}
}

// TestParseFontFacesFails: a rule the parser cannot read fails it rather than
// go missing, as one without its subset's comment or without a descriptor.
func TestParseFontFacesFails(t *testing.T) {
	t.Parallel()

	rule := func(comment, unicodeRange string) string {
		return comment + "@font-face {\n  font-family: 'Testa';\n  font-style: normal;\n  font-weight: 400;\n" +
			"  src: url(https://fonts.gstatic.com/s/testa/v7/a.woff2) format('woff2');\n" + unicodeRange + "}\n"
	}

	for _, tc := range []struct{ name, css, want string }{
		{"no subset", rule("", "  unicode-range: U+0000-00FF;\n"), "1 of 1 rules"},
		{"no unicode range", rule("/* latin */\n", ""), "names no family, style or unicode range"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if _, err := parseFontFaces([]byte(tc.css)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error containing %q", err, tc.want)
			}
		})
	}
}

// TestPlaceKeepsTheFileNameToLettersAndDigits: a subset Google names with
// brackets, as it numbers the slices of a CJK font, gives a file name
// without them.
func TestPlaceKeepsTheFileNameToLettersAndDigits(t *testing.T) {
	t.Parallel()

	f := fontFace{subset: "[12]", style: "normal", weights: []int{400}, url: "https://fonts.gstatic.com/s/notosansjp/v53/a.woff2"}
	if err := f.place(); err != nil {
		t.Fatal(err)
	}

	if want := "notosansjp-v53-12-normal-400.woff2"; f.file != want {
		t.Errorf("the file is %q, want %q", f.file, want)
	}
}
