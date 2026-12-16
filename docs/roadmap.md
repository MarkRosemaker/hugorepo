# Roadmap

Work not yet done in this module. Entries about the `hugo` kind itself are on
devtool's roadmap.

## Golden files

Phase 4 of the design compares the example site's output with files committed
under `testdata/`, so a change that alters what a module renders shows in the
diff.

## Fix configuration

Hugo deprecates configuration keys as well as template fields, and the strict
build fails on those warnings too: theme-docsy's example site sets
`imaging.quality`, which v0.163 split into `imaging.jpeg.quality`,
`imaging.webp.quality` and `imaging.avif.quality`. `Fix` rewrites templates
only. Rewriting TOML, YAML and JSON in place, keeping their comments and
layout, needs a way chosen.
