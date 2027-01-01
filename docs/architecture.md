# Architecture

`Repository` embeds a `Checkout`: the files of a working tree, and commands
run in its root. A `*ghrepo.Repository` is one, which is what a
maintained run has; a checkout on the machine, which `devtool hugo test` runs
in, is another. It runs Hugo, the binary in its `Hugo` field or the one on
PATH, in the root, and does to a Hugo module or theme what gorepo does to Go
code, so devtool's `hugo` kind can maintain one the way its other kinds
maintain Go. A failed command is a `ghrepo.ExecError` holding its output,
however the checkout reported it.

## What a Hugo repository is

`IsHugo` asks for a go.mod, no `.go` file outside `_vendor/` and
`node_modules/`, and a Hugo configuration or one of the folders Hugo mounts
from a module (`layouts/`, `assets/`, …) at the root. Eleven faetools modules
have no configuration of their own, only `layouts/`, so a configuration alone
would miss them. It takes a filesystem rather than a `Repository`, so devtool
can ask it of a clone before deciding what to open the clone as.

`Role` says theme for a `theme.toml` or a name starting `theme-`, and module
otherwise. A caller with a setting of its own asks that first.

## Imports and dependencies

`Imports` reads the configuration Hugo reads by default: `hugo.*` and
`config.*` at the root, and the files in `config/_default`, where `config.*`
and `hugo.*` hold a whole configuration and `module.*` the module setting. It
reads TOML, YAML and JSON, and keys in any case, as Hugo does. It takes
`module.imports` without the disabled ones, and the older `theme` setting.

`Dependencies` is go.mod's requires followed by the imports go.mod lacks, with
no version. Hugo builds with the configuration, so an import counts towards the
order devtool maintains repositories in even where go.mod forgot it, as
theme-docsy's does font-font-awesome.

## Updating dependencies

`UpdateDependencies` runs `hugo mod get -u ./...`, which updates the module and
every Hugo project under it, such as the example site. `hugo mod get` hands its
arguments to `go get`, so it takes no `--source`; `./...` is how it reaches
them. Then `hugo mod tidy --source <dir>` for each project, and `hugo mod
vendor` where the project already has `_vendor/`, both with
`--ignoreVendorPaths '**'`. Hugo takes a module from `_vendor/` wherever it
is there, as it was before the update. Tidying parses the templates, so
without the flag it fails on a vendored module written for an older Hugo,
though its latest version is fine; and the vendor command writes back what
was vendored: go.mod moves and `_vendor/` stays.

The update runs until it moves nothing, ten times at most before it fails
naming the go.mod files still moving. Hugo lists the modules active before it
updates and runs `go get -u` on each, which moves that module alone: a module
with no Go code has no packages whose dependencies `-u` would move too. So a
module that only a newer version of another imports comes in at the version
that one requires, and the next run moves it to its latest. module-menu-large
met this when a newer font-font-awesome brought in css-bundler from before
the fix it needed. The update ignores `_vendor/` as the vendor does, through
`HUGO_IGNOREVENDORPATHS`, since `hugo mod get` hands its flags to `go get`:
otherwise Hugo lists a vendoring project's modules from what it vendored
before the update, and never sees what a newer one imports. `go mod tidy` would delete every require of a module with no
Go code, so it never runs.

A require that go.mod replaces with a local folder keeps its version. The
example site requires the module it shows, replaced with `../`, and `get -u`
moves that require to the module's latest commit. That commit is the one the
previous run made, so without this every run would commit a bump of the last.
A go.mod nothing moved in is not rewritten.

A project with a `package-lock.json` gets `npm update --package-lock-only`:
the lock moves to the latest each package's range in `package.json` allows,
and nothing is installed, so a repository that commits `node_modules/` keeps
it as it is. Hugo v0.172 runs PostCSS under Node's permission model, where
Node 22's `fs.existsSync` throws on a path outside the project. browserslist
before 4.25.2 looks for `package.json` in the example site's parent that way
and stops the build, so a stale lock is a broken build.

## Google fonts

`UpdateGoogleFont` keeps a font module serving the latest files of a family on
Google Fonts. It asks Google's CSS API, the one a site's link to Google Fonts
asks, for each weight from 100 to 900, upright and italic; the API answers 400
Bad Request for a variant the family lacks. Then it asks for all the variants
it found at once: asked for one weight, Google serves a file of that weight
alone, and asked for several, as a site asks, a variable font's one file for
all of them. Google picks the format by the user agent, and the request is a
browser's of today, so every file is WOFF2.

Google splits each variant into subsets, a file each with the unicode range it
covers. Each goes to `assets/fonts/<family>-<version>-<subset>-<style>-<weights>.woff2`,
the family and version as Google's path to the file names them, and
`assets/css/<module>.css.tpl` declares them, a block per subset. A site gets a
subset's block where its `fontSubsets` parameter lists the subset, and only
latin where it sets none. css-bundler runs the stylesheet as a template and
publishes the files it links to.

A file already there is not downloaded again, since its name holds the
version. A font file the stylesheet no longer declares is removed; anything
else in the folder, such as a licence, stays. The parser fails on a rule it
cannot read rather than leave it out.

The caller names the family as Google does. The API tells "PT Sans" from "Pt
Sans", so a module's name cannot give it.

## Fixing deprecations

`Fix` does to the templates of the repository and of each Hugo project in it,
in their `layouts/`, what `go fix` does to Go: it rewrites what Hugo has
deprecated or removed to what Hugo's message names in its place, such as
`.Site.LanguageCode` to `.Site.Language.Locale` and `site.Data` to
`hugo.Data`. `deprecations` in `fix.go` lists them.

It parses each template with Go's `text/template/parse`, which Hugo's
templates share, with function checks off, since Hugo's functions are not
Go's. A rewrite applies to a chain of fields, so `.Site.Data` read from `.`,
`$`, a variable, `.Page` or the `site` function is rewritten, and `$m.Data`
or the text `site.Data` outside an action is not. Templates hold no type, so
a field named `Site` on anything is taken for a site. The parser places a
chain of two fields or more at its second, so `chain` works the start out
from the first.

A template that does not parse fails `Fix`, as it would fail Hugo. A template
with nothing to rewrite is not written, so a second run changes nothing.

`Fix` then rewrites the configuration of each project, in every environment:
`hugo` or `config` at its root and every file of each folder in `config/`,
where a file named after a setting holds that setting, as `languages.yaml`
holds `languages`. `configFixes` in `fixconfig.go` lists what Hugo v0.173
deprecates, each with where its value goes:

- a key renamed, as `languageCode` to `locale` and a language's
  `languageName` to `label`, a `*` in the table standing for any language;
- a key moved under another, as `minifyOutput` to `minify.minifyOutput` and
  `cleanDestinationDir` to `build.cleanDestinationDir.enable`, the bools
  only, since a `minify` mapping is the setting as it is now;
- a value turned into what the new key takes: a render hook's
  `enableDefault` of `true` or `false` becomes `useEmbedded` of `fallback`
  or `never`;
- a key split by image format: `imaging.quality` into JPEG's, WebP's and
  AVIF's, and `compression` and `hint` into WebP's and AVIF's, as Hugo fell
  back to the shared one for each.

A key already set where the value would go keeps its value, as Hugo prefers
it. YAML, the format the portfolio's configuration is written in, but for
four PostCSS lists in JSON, is rewritten through `yaml.v3`'s node tree. A
key that takes the old one's place keeps its comments and its place among
the keys around it; one that goes into a mapping already there goes at its
end. A file with nothing to rewrite keeps its bytes, while one rewritten
comes out in `yaml.v3`'s layout, two spaces to an indent. TOML and JSON
hold no comments a round trip through their decoders would keep, so a deprecated setting in one fails `Fix`, naming the file, the
setting and what to use. So does one whose value the new setting cannot
take, and one Hugo names no direct replacement for, as `imaging.exif`,
whose `imaging.meta` is shaped differently. `Fix` rewrites what it can
before it fails.

## Formatting

`Format` formats the templates `Fix` reads, as gofmt formats Go, with
[tmplkit](https://github.com/MarkRosemaker/tmplkit), which runs the gotmplfmt
on PATH and makes sure each template still renders what it did. In HTML
and XML, tmplkit also removes trailing whitespace, runs of blank lines and
blank lines right inside a block, which render as any other whitespace
there. It takes the extensions gotmplfmt formats and leaves other files,
such as `index.json`, alone.

A template tmplkit refuses, because formatting would change what it
renders, stays as it is, and `Format` returns its `*tmplkit.OutputError`
once it has formatted the rest. The error names the line and the text as it
is and as it would be. Rewrite the template so that formatting leaves its
output alone, or start it with `{{- /* gotmplfmt-ignore-all */ -}}` on a
line of its own, which renders nothing.

## Vetting

`Vet` vets the templates of the repository and of each Hugo project in it
with tmplkit, as go vet does Go code: a partial no module defines, a
`templates.Exists` that is always false, a function or namespace member
Hugo does not have, a call with the wrong number of arguments, and what
breaks a partial's or shortcode's contract, in the templates and in the
shortcode calls of each project's pages.

tmplkit needs the templates of every module a project imports, so `Vet`
asks Hugo for them: `hugo config mounts` lists the project, then each
module it imports, directly or not, with the folder Hugo takes it from
(`_vendor/`, the module cache, or the folder a `replace` names) and where
it mounts what. `Vet` builds each module's `layouts` from those mounts, as
Hugo does, so a folder mounted at `layouts/_partials/hooks` counts, and of
two mounts with a template of the same name the first wins. A mount's
`includeFiles`, `excludeFiles` and `lang` are not applied. Hugo fetches a
module it has nowhere, as a build does. `--quiet` keeps the lines Hugo
writes while it downloads modules out of the JSON it prints,
which `--logLevel` does not reach, and `--logLevel error` keeps its
warnings out. `--ignoreVendorPaths <module>`, as in the build test, has
an example site take the repository's templates, not a copy it vendors.

A project's pages are the files it mounts in `content`, which tmplkit reads
for shortcode calls. A file two mounts reach is read once, as theme-docsy's
example site mounts `content` and, for Norwegian, `content/no` again. Two
languages may mount different files at the same path, so pages are kept by
the file they come from, not by where Hugo mounts them. The pages of an
imported module are its own repository's to vet.

A problem names its template or page by its path in the repository, or by
its absolute path where a mount brings it from outside.

## Linting

`Lint` lints the templates of the repository and of each Hugo project in it
with tmplkit, as Go's linters do Go code: a partial or render hook that does
not start with its contract. It reads a project's templates as `Vet` does,
from `hugo config mounts`, but lints only the project's own, the first
module listed. An imported module is linted in its own repository, and an
example site imports the repository, whose templates would otherwise be
reported twice. A problem names its template as `Vet`'s do.

## Migrating Sass

`MigrateSass` does for the stylesheets what `Fix` does for the templates,
with the Sass migrator, the Sass team's own tool. Dart Sass warns of what it
deprecates, and the strict build fails on a warning. It runs two of the
migrator's migrations, `division` and `if-function`, over every `.scss` and
`.sass` file of the repository's own, its example site's included. The
migrator rewrites only the files it is given, so the `_vendor` and
`node_modules` copies of other modules' stylesheets stay as their own
repositories have them. A stylesheet with nothing to migrate is left as it
is, so a second run changes nothing, and one the migrator cannot parse fails
it.

Those two read no stylesheet a stylesheet loads, which Hugo finds through
its module mounts and the migrator could not. They also compile to the same
CSS: on module-podcast's player and on Bootstrap 5.3's sources, byte for
byte. The others are left out. `module` needs the loaded stylesheets, and
Bootstrap 5.3 no longer compiles after it. `color` changes what Bootstrap's
`luminance()` computes until it fails. `calc-interpolation` changes
Bootstrap's CSS.

## The build test

`BuildCover` copies the clone, `.git` included for sites that show when a page
changed, to a temporary folder, installs the example site's npm packages there
(`npm ci` where it has a `package-lock.json`), and builds the example site
twice:

1. `--printUnusedTemplates`, which lists every template no page used and
   writes `hugo_stats.json`.
2. Strict: `--panicOnWarning --printI18nWarnings --printPathWarnings`, seeing
   the first build's `hugo_stats.json`, as a site's second build does.

Both builds pass `--ignoreVendorPaths <module>`, the path the repository's
go.mod declares. An example site that vendors the module it shows, as
theme-docsy's does, would otherwise build that copy: no repair would reach
the build, and Hugo would report the copy's unused templates, not the
repository's, so the coverage would count every template as used.

The two flags cannot share a build: `--panicOnWarning` stops at the first
unused template. Building a copy keeps the clone clean: Hugo writes
`.hugo_build.lock`, `hugo_stats.json` and `resources/`, and some example sites
track the last two. A clone a test left dirty would have its changes blamed on
the next task.

The coverage is the share of the files in the repository's own `layouts/`
that a build used, to one decimal: 100 with no templates, 0 with no example
site. The builds are the first and each golden test's first, which lists
unused templates too, so a template counts as unused only where every one of
them reports it. An example site stays small, and a template it leaves
unused gets a golden test of its own, as [Golden output](#golden-output)
says. Templates of the example site and of imported modules do not count. Both wordings of the warning are read: Hugo
v0.172's `source "<path>"` and v0.140's `source file <path>`.

A failed build's error keeps only the `WARN` and `ERROR` lines of its output.

## A site's build

`BuildSite` builds the repository itself, a site, into a folder of the caller's:
in a copy as `BuildCover` makes it, with the npm packages installed, minified
and with `--cleanDestinationDir`, so the folder holds nothing but what the
build wrote. It builds twice, the second build pruning the CSS by the
`hugo_stats.json` the first wrote, and is not strict: a site's warnings, such
as a link that no longer answers, do not fail it.

## Golden output

After the two builds, `BuildCover` builds the example site again, and each
golden test, and compares what they render with their golden output.
`WriteGolden` builds the same and writes it. Each golden build is two: the
first renders to memory and writes the project's `hugo_stats.json`, which
css-bundler's PurgeCSS reads during the second, and lists the templates no
page used, which [the coverage](#the-build-test) counts. With one, the pages hung on
the `hugo_stats.json` in the copy: `WriteGolden` builds a fresh copy, and
font-google-roboto's committed one listed nothing, so PurgeCSS stripped every
rule and the golden output linked no stylesheet, while `BuildCover`'s, after
its two builds, did. A difference is a
`GoldenError`, one line per page: the first line that differs, a long one cut
around where it does, or that the page is new or gone.

- **The example site's** is in `exampleSite/golden/`, each page at its path in
  the built site. The example site has a go.mod of its own, so the folder is
  in that module and stays out of the zip a site downloads the repository's
  module as. An example site with no `golden/` has nothing to compare.
- **A golden test** is a txtar archive in `testdata/`, like a Go test's: a
  small site that shows one thing, and under `golden/` what it renders. Its
  site gets what makes the example site build: the example site's go.mod,
  with the repository replaced by the copy, its go.sum, `_vendor/`, npm files
  and installed packages, hard-linked, and a `config/_default/module.yaml`
  importing the repository unless the archive has one. A test with no golden
  output fails.

The golden build is the production one, as `hugo.IsProduction` changes what
module-head, module-css-bundler and theme-docsy render, but unminified, so a
change reads as a diff of lines. `HUGO_MINIFY_MINIFYOUTPUT=false` turns off
the minifying devtool sets in `config/production/minify.yaml`, which
`--minify=false` does not; a checkout runs a command with no variables of its
own, so the build runs under `env`. It builds the same pages every time:
`--clock 2000-01-01T00:00:00Z`, so a year shown is the same in every year;
`TZ=UTC`, so a time Hugo prints in the machine's zone, such as `now` or a
date parsed with an offset, prints the same on the runner as on a laptop;
`--buildFuture --buildExpired`, so the clock decides no page; and
`--enableGitInfo=false`, since a page's date from git would change with the
commit that writes its golden output. The clock keeps running from where
it is set, so a template that prints `now` to the second still differs from
build to build; module-podcast's feed did, and now dates itself by its newest
episode.

It keeps the HTML, XML and JSON pages, not stylesheets, scripts or images,
and normalizes each to what its templates decide. Fingerprints, processed
images' hashes (any run of 16 hex digits or more) and integrity hashes, HTML
escapes included, become placeholders, since they change with every
stylesheet, script and image; so does Hugo's version. Lines lose trailing
white space and blank lines go.

## Hugo itself

Nothing here installs Hugo, Dart Sass or the Sass migrator: devtool pins and
installs all three. `go install github.com/gohugoio/hugo@<version>` builds a
complete Hugo on Linux and macOS alike, WebP encoding included, and stamps the
version into its build info, so devtool installs it as it does its other
tools. Hugo's release archives would cover Linux only: macOS gets an installer
package. Dart Sass and the migrator are not Go: devtool fetches them from npm.
