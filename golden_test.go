package hugorepo

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/afero"
	"golang.org/x/tools/txtar"
)

// fakeGolden stands in for Hugo. Every build ends writing hugo_stats.json, and
// only the golden build, the one without git dates, writes pages, unless it
// renders to memory: one that holds what normalizing replaces and what the
// build was given, a JSON page and a stylesheet. The page links the
// stylesheet only where hugo_stats.json said what it uses as the build began,
// as PurgeCSS leaves css-bundler nothing to link otherwise. Asked for the
// unused templates, and logging warnings, it names those of the module's
// partials a, b and c that the module has: the example site leaves a and b
// unused, a golden test b and c.
const fakeGolden = `
src=
dest=
golden=
memory=
level=
unused=
while [ $# -gt 0 ]; do
	case "$1" in
	--source) src=$2; shift ;;
	--destination) dest=$2; shift ;;
	--enableGitInfo=false) golden=1 ;;
	--renderToMemory) memory=1 ;;
	--logLevel) level=$2; shift ;;
	--printUnusedTemplates) unused=1 ;;
	esac
	shift
done
target=$(sed -n 's/^replace example.com\/module-x => //p' "$src/go.mod")
if [ -n "$unused" ] && [ "$level" != error ]; then
	case "$target" in
	../) root=$(dirname "$src"); left="a b" ;;
	*) root=$target; left="b c" ;;
	esac
	for t in $left; do
		[ -f "$root/layouts/partials/$t.html" ] &&
			echo "WARN  Template /_partials/$t.html is unused, source \"$root/layouts/partials/$t.html\""
	done
fi
stats=$(cat "$src/hugo_stats.json" 2>/dev/null)
echo '{"used":["link"]}' > "$src/hugo_stats.json"
[ -n "$golden" ] && [ -z "$memory" ] || exit 0
mkdir -p "$dest/posts"
{
	echo '<!DOCTYPE html>  '
	printf '\n'
	echo '<meta name="generator" content="Hugo 0.173.0">'
	case "$stats" in *link*) echo '<link href="/m.min.d2399ce6649c41a6b3a5aa24eb0f2805dca361089961ee5cbdb9d9ad2670c3a9.css" integrity="sha256-0jmc5mScQaazp+Zkn0GmsGozmoJSgrBNQ8yLOK4tP3k=">' ;; esac
	echo '<img src="/logo_hu_a3c7e58bc15c9024.webp">'
	echo "minify=$HUGO_MINIFY_MINIFYOUTPUT"
	echo "tz=$TZ"
	case "$target" in */hugorepo-*/repo) echo "module from $(head -1 "$target/go.mod")" ;; esac
	[ -f "$src/node_modules/postcss/index.js" ] && echo 'npm packages'
	cat "$src/config/_default/module.yaml" 2>/dev/null
	cat "$src/content/_index.md" 2>/dev/null
} > "$dest/index.html"
echo '{"a":1}' > "$dest/posts/index.json"
echo 'p{}' > "$dest/style.css"
`

// fakeNpm installs a package where it is told to.
const fakeNpm = `
while [ $# -gt 0 ]; do
	case "$1" in --prefix) mkdir -p "$2/node_modules/postcss"; echo x > "$2/node_modules/postcss/index.js"; shift ;; esac
	shift
done
`

// goldenFiles is a module with an example site whose page says it builds the
// module, and whose hugo_stats.json lists nothing, as one committed from a
// failed build does.
var goldenFiles = map[string]string{
	"exampleSite/hugo_stats.json":     "{}\n",
	"go.mod":                          "module example.com/module-x\n",
	"layouts/partials/x.html":         "x",
	"exampleSite/go.mod":              "module example.com/module-x/exampleSite\n\nrequire example.com/module-x v0.0.0\n\nreplace example.com/module-x => ../\n",
	"exampleSite/content/_index.md":   "the example site\n",
	"exampleSite/golden/old/gone.xml": "<stale/>\n",
}

// wantExamplePage is the example site's page as fakeGolden writes it,
// normalized.
const wantExamplePage = `<!DOCTYPE html>
<meta name="generator" content="Hugo {version}">
<link href="/m.min.{hash}.css" integrity="{integrity}">
<img src="/logo_hu_{hash}.webp">
minify=false
tz=UTC
the example site
`

func newGoldenRepo(t *testing.T, files map[string]string) (Repository, string) {
	t.Helper()

	repo := newTestRepo(t, "module-x", files)

	bin, log := fakeTool(t, "hugo", fakeGolden)
	repo.Hugo = bin

	return repo, log
}

func TestWriteGolden(t *testing.T) {
	repo, log := newGoldenRepo(t, goldenFiles)

	if err := repo.WriteGolden(t.Context()); err != nil {
		t.Fatal(err)
	}

	files := snapshot(t, repo)

	if got := files["exampleSite/golden/index.html"]; got != wantExamplePage {
		t.Errorf("golden index.html =\n%s\nwant\n%s", got, wantExamplePage)
	}

	if got := files["exampleSite/golden/posts/index.json"]; got != "{\"a\":1}\n" {
		t.Errorf("golden posts/index.json = %q", got)
	}

	for _, name := range []string{"exampleSite/golden/style.css", "exampleSite/golden/old/gone.xml"} {
		if _, ok := files[name]; ok {
			t.Errorf("%s is in the golden output", name)
		}
	}

	// Twice: the first to memory, for hugo_stats.json and the unused
	// templates, then the same to disk, logging errors only.
	runs := calls(t, log)
	if len(runs) != 2 {
		t.Fatalf("hugo ran %d times, want twice: %q", len(runs), runs)
	}

	common, ok := strings.CutSuffix(runs[1], " --logLevel error")
	if !ok {
		t.Errorf("golden build = %q, want it to log errors only", runs[1])
	}

	if want := common + " --renderToMemory --logLevel warn --printUnusedTemplates"; runs[0] != want {
		t.Errorf("first golden build = %q, want %q", runs[0], want)
	}

	for _, flag := range []string{
		"--clock 2000-01-01T00:00:00Z", "--buildFuture", "--buildExpired", "--enableGitInfo=false",
		"--ignoreVendorPaths example.com/module-x", "--noBuildLock",
	} {
		if !strings.Contains(runs[1], flag) {
			t.Errorf("golden build = %q, want %s", runs[1], flag)
		}
	}

	if strings.Contains(runs[1], "--minify") || strings.Contains(runs[1], "--renderToMemory") {
		t.Errorf("golden build = %q, which minifies or writes nothing", runs[1])
	}
}

// TestWriteGoldenFailsWithItsFirstBuild: a golden build that fails as it
// renders to memory fails the write with what Hugo said, and writes nothing.
func TestWriteGoldenFailsWithItsFirstBuild(t *testing.T) {
	repo := newTestRepo(t, "module-x", goldenFiles)
	repo.Hugo, _ = fakeTool(t, "hugo", `case "$*" in *--renderToMemory*) echo 'ERROR render of "/" failed'; exit 1 ;; esac`+"\n"+fakeGolden)

	if err := repo.WriteGolden(t.Context()); err == nil || !strings.Contains(err.Error(), `render of "/" failed`) {
		t.Errorf("err = %v, want Hugo's error", err)
	}

	if files := snapshot(t, repo); files["exampleSite/golden/index.html"] != "" || files["exampleSite/golden/old/gone.xml"] == "" {
		t.Error("the failed write changed the golden output")
	}
}

func TestBuildCoverComparesGolden(t *testing.T) {
	repo, log := newGoldenRepo(t, goldenFiles)

	if err := repo.WriteGolden(t.Context()); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.BuildCover(t.Context()); err != nil {
		t.Fatalf("BuildCover() against what WriteGolden wrote = %v", err)
	}

	// the two builds of the coverage, then the golden two
	if runs := calls(t, log); len(runs) != 2+4 {
		t.Errorf("hugo ran %d times, want 4 after WriteGolden's 2: %q", len(runs)-2, runs[2:])
	}

	writeFiles(t, repo, map[string]string{
		"exampleSite/content/_index.md":   "a changed site\n",
		"exampleSite/golden/old/gone.xml": "<stale/>\n",
	})

	if err := repo.Remove("exampleSite/golden/posts/index.json"); err != nil {
		t.Fatal(err)
	}

	_, err := repo.BuildCover(t.Context())

	goldenErr, ok := errors.AsType[GoldenError](err)
	if !ok {
		t.Fatalf("err = %v, want a GoldenError", err)
	}

	want := []string{
		`exampleSite/golden/index.html: line 7 is "the example site", the build wrote "a changed site"`,
		"exampleSite/golden/old/gone.xml: no longer built",
		"exampleSite/golden/posts/index.json: built, but not in the golden output",
	}
	if !slices.Equal(goldenErr.Diffs, want) {
		t.Errorf("diffs =\n%s\nwant\n%s", strings.Join(goldenErr.Diffs, "\n"), strings.Join(want, "\n"))
	}

	if !strings.HasPrefix(err.Error(), "3 pages differ from the golden output:\n") {
		t.Errorf("err = %q", err)
	}
}

// TestBuildCoverWithoutGolden: an example site with no golden output has
// none to compare, and costs no build.
func TestBuildCoverWithoutGolden(t *testing.T) {
	files := maps.Clone(goldenFiles)
	delete(files, "exampleSite/golden/old/gone.xml")

	repo, log := newGoldenRepo(t, files)

	if _, err := repo.BuildCover(t.Context()); err != nil {
		t.Fatal(err)
	}

	if runs := calls(t, log); len(runs) != 2 {
		t.Errorf("hugo ran %d times, want the coverage's 2: %q", len(runs), runs)
	}
}

const archive = `A small site: the module, its page and what it renders.
-- hugo.yaml --
title: Test
-- content/_index.md --
a golden test
`

func TestGoldenTests(t *testing.T) {
	files := maps.Clone(goldenFiles)
	delete(files, "exampleSite/golden/old/gone.xml")
	files["exampleSite/package.json"] = "{}"
	files["testdata/small.txtar"] = archive
	files["testdata/own.txtar"] = "-- config/_default/module.yaml --\nimports: []\n"
	files["testdata/notes.md"] = "not a test"

	repo, _ := newGoldenRepo(t, files)

	npm, _ := fakeTool(t, "npm", fakeNpm)
	onPath(t, npm)

	if err := repo.WriteGolden(t.Context()); err != nil {
		t.Fatal(err)
	}

	a := txtar.Parse([]byte(readFile(t, repo, "testdata/small.txtar")))

	if string(a.Comment) != "A small site: the module, its page and what it renders.\n" {
		t.Errorf("comment = %q", a.Comment)
	}

	var names []string
	for _, f := range a.Files {
		names = append(names, f.Name)
	}

	if want := []string{"hugo.yaml", "content/_index.md", "golden/index.html", "golden/posts/index.json"}; !slices.Equal(names, want) {
		t.Errorf("files = %q, want %q", names, want)
	}

	wantPage := strings.Replace(wantExamplePage, "the example site\n",
		"module from module example.com/module-x\nnpm packages\nimports:\n  - path: example.com/module-x\na golden test\n", 1)
	if got := string(a.Files[2].Data); got != wantPage {
		t.Errorf("golden/index.html =\n%s\nwant\n%s", got, wantPage)
	}

	// An archive that imports modules itself keeps its own configuration.
	if own := readFile(t, repo, "testdata/own.txtar"); !strings.Contains(own, "-- golden/index.html --") ||
		!strings.Contains(own, "imports: []\n") || strings.Contains(own, "path: example.com/module-x") {
		t.Errorf("own.txtar =\n%s", own)
	}

	if got := readFile(t, repo, "testdata/notes.md"); got != "not a test" {
		t.Errorf("testdata/notes.md = %q", got)
	}

	if _, err := repo.BuildCover(t.Context()); err != nil {
		t.Fatalf("BuildCover() against what WriteGolden wrote = %v", err)
	}

	// Writing again replaces the golden output rather than adding to it.
	before := readFile(t, repo, "testdata/small.txtar")

	if err := repo.WriteGolden(t.Context()); err != nil {
		t.Fatal(err)
	}

	if after := readFile(t, repo, "testdata/small.txtar"); after != before {
		t.Errorf("writing again changed small.txtar:\n%s\nwas\n%s", after, before)
	}

	writeFiles(t, repo, map[string]string{
		"testdata/small.txtar": strings.Replace(readFile(t, repo, "testdata/small.txtar"), "a golden test\n-- golden", "a changed test\n-- golden", 1),
		"testdata/none.txtar":  archive,
	})

	_, err := repo.BuildCover(t.Context())

	goldenErr, ok := errors.AsType[GoldenError](err)
	if !ok {
		t.Fatalf("err = %v, want a GoldenError", err)
	}

	want := []string{
		"testdata/none.txtar: no golden output",
		`testdata/small.txtar: golden/index.html: line 11 is "a golden test", the build wrote "a changed test"`,
	}
	if !slices.Equal(goldenErr.Diffs, want) {
		t.Errorf("diffs =\n%s\nwant\n%s", strings.Join(goldenErr.Diffs, "\n"), strings.Join(want, "\n"))
	}
}

// TestBuildCoverCountsGoldenTests: a template the example site leaves unused
// counts as used where a golden test uses it, and as unused only where every
// build leaves it so.
func TestBuildCoverCountsGoldenTests(t *testing.T) {
	files := maps.Clone(goldenFiles)
	delete(files, "exampleSite/golden/old/gone.xml")

	for _, name := range []string{"a", "b", "c"} {
		files["layouts/partials/"+name+".html"] = name
	}

	repo, log := newGoldenRepo(t, files)

	// The example site leaves a and b of x, a, b and c unused.
	if cov, err := repo.BuildCover(t.Context()); err != nil || cov != 50 {
		t.Fatalf("BuildCover() = %v, %v, want 50 without a golden test", cov, err)
	}

	writeFiles(t, repo, map[string]string{"testdata/small.txtar": archive})

	if err := repo.WriteGolden(t.Context()); err != nil {
		t.Fatal(err)
	}

	// The golden test uses a, and leaves b and c unused: only b is left
	// unused by both.
	if cov, err := repo.BuildCover(t.Context()); err != nil || cov != 75 {
		t.Errorf("BuildCover() = %v, %v, want 75 with the golden test", cov, err)
	}

	// A golden test that fails still counts, for the coverage BuildCover
	// returns with the GoldenError.
	writeFiles(t, repo, map[string]string{
		"testdata/small.txtar": strings.Replace(readFile(t, repo, "testdata/small.txtar"), "a golden test\n-- golden", "a changed test\n-- golden", 1),
	})

	cov, err := repo.BuildCover(t.Context())
	if _, ok := errors.AsType[GoldenError](err); !ok || cov != 75 {
		t.Errorf("BuildCover() = %v, %v, want 75 and a GoldenError", cov, err)
	}

	for _, run := range calls(t, log) {
		if strings.Contains(run, "--renderToMemory") && !strings.Contains(run, "--printUnusedTemplates") {
			t.Errorf("golden build to memory = %q, which lists no unused templates", run)
		}
	}
}

func TestGoldenTestNeedsTheExampleSitesModules(t *testing.T) {
	repo, _ := newGoldenRepo(t, map[string]string{
		"go.mod":                        "module example.com/module-x\n",
		"exampleSite/content/_index.md": "x\n",
		"testdata/small.txtar":          archive,
	})

	err := repo.WriteGolden(t.Context())
	if err == nil || !strings.Contains(err.Error(), "testdata/small.txtar: a golden test needs the example site's go.mod") {
		t.Errorf("err = %v", err)
	}
}

func TestNormalize(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"a  \n\n\t\nb\r\n", "a\nb\n"},
		{"/f.en.min.cf7e7dfac17fc372013f21bd760d9dfa0f04cd768edd4052ab9e5f42ea1066e6.js", "/f.en.min.{hash}.js\n"},
		{"/favicon-16x16.jpg_14766749592818970967", "/favicon-16x16.jpg_{hash}\n"},
		// a processed image's hash whose leading zero Hugo left out
		{"/a_hu_8661cef4cd92376.png", "/a_hu_{hash}.png\n"},
		{`integrity="sha384-oqVuAfXRKap7fdgcCY5uykM6+R9GqQ8K/uxy9rx7HNQlGYl1kPzQho1wx4JwY8wC"`, `integrity="{integrity}"` + "\n"},
		{`integrity="sha256-z359&#43;sF/w3IBP&#43;Aqh9CTsKb2niq8IblnKm9DrAkzcxzIlV4LOWyFmM="`, `integrity="{integrity}"` + "\n"},
		{"Built with Hugo 0.173.0.", "Built with Hugo {version}.\n"},
		{"a short 0123456789abcde stays", "a short 0123456789abcde stays\n"},
		{"", ""},
	} {
		if got := string(normalize([]byte(tc.in))); got != tc.want {
			t.Errorf("normalize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestWriteGoldenWithoutExampleSite: there is nothing to build.
func TestWriteGoldenWithoutExampleSite(t *testing.T) {
	repo, log := newGoldenRepo(t, map[string]string{"go.mod": "module example.com/module-x\n"})

	if err := repo.WriteGolden(t.Context()); err != nil {
		t.Fatal(err)
	}

	if runs := calls(t, log); len(runs) != 0 {
		t.Errorf("hugo ran: %q", runs)
	}

	if ok, _ := afero.DirExists(repo, GoldenDir); ok {
		t.Error("golden output written for no example site")
	}
}

// A line longer than a message holds is cut around where it differs, so that
// the two do not read the same.
func TestFirstDiff(t *testing.T) {
	long := strings.Repeat("ü", 200)

	for _, tc := range []struct{ name, want, got, diff string }{
		{"short lines", "a\nb c", "a\nb d", `line 2 is "b c", the build wrote "b d"`},
		{"an indent", "a", "\ta", `line 1 is "a", the build wrote "\ta"`},
		{"a line gone", "a\nb", "a", `line 2 is "b", the build wrote empty`},
		{
			"late in a long line", long + "a", long + "b",
			`line 1 is "…` + long[:80] + `a", the build wrote "…` + long[:80] + `b"`,
		},
		{
			"early in a long line", "a" + long, "b" + long,
			`line 1 is "a` + long[:198] + `…", the build wrote "b` + long[:198] + `…"`,
		},
		{"a long line cut short", long + "a", long, `line 1 is "…` + long[:80] + `a", the build wrote "…` + long[:80] + `"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := firstDiff([]byte(tc.want), []byte(tc.got)); got != tc.diff {
				t.Errorf("firstDiff = %s\nwant %s", got, tc.diff)
			}
		})
	}
}

// Golden output written before normalize made a placeholder of a short image
// hash holds the hash itself, as module-images' did, and still matches a
// build's page; a page that differs in more still differs.
func TestCompareGoldenNormalizesTheGoldenOutput(t *testing.T) {
	want := map[string][]byte{
		"a.html": []byte("<source srcset=\"/a_hu_333af9a8fa57dda.webp\">\n"),
		"b.html": []byte("<img src=\"/b_hu_333af9a8fa57dda.png\" alt=\"old\">\n"),
	}
	got := map[string][]byte{
		"a.html": normalize([]byte("<source srcset=\"/a_hu_e51d3a8f0c2b4d7.webp\">\n")),
		"b.html": normalize([]byte("<img src=\"/b_hu_e51d3a8f0c2b4d7.png\" alt=\"new\">\n")),
	}

	diffs := compareGolden("g/", want, got)
	if len(diffs) != 1 || !strings.HasPrefix(diffs[0], "g/b.html: ") {
		t.Errorf("diffs = %q, want only b.html", diffs)
	}
}
