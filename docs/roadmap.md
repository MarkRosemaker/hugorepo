# Roadmap

Work not yet done in this module. Entries about the `hugo` kind itself are on
devtool's roadmap.

## Install Dart Sass

Hugo has dropped LibSass, so `toCSS` on SCSS needs Dart Sass on PATH.
module-css-bundler, which thirteen faetools modules import and both themes
reach through module-head, fails without it: "TOCSS-DART: … Dart Sass not found". Dart Sass is
not Go, so `go install` cannot build it: something has to fetch the pinned
release and `BuildCover` put it on the build's PATH. Dart Sass's releases publish no checksums, so how a download is
checked needs deciding.

## Golden files

Phase 4 of the design compares the example site's output with files committed
under `testdata/`, so a change that alters what a module renders shows in the
diff.

## Generators for the hugo kind

The README, Makefile, .gitignore, AGENTS.md and workflow variants the design
lists for Hugo repositories.
