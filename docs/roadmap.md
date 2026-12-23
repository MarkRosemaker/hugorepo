# Roadmap

Work not yet done in this module. Entries about the `hugo` kind itself are on
devtool's roadmap.

## Fix configuration

Hugo deprecates configuration keys as well as template fields, and the strict
build fails on those warnings too: theme-docsy's example site sets
`imaging.quality`, which v0.163 split into `imaging.jpeg.quality`,
`imaging.webp.quality` and `imaging.avif.quality`. `Fix` rewrites templates
only. Rewriting TOML, YAML and JSON in place, keeping their comments and
layout, needs a way chosen.
