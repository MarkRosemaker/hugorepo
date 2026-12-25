---
tagline: Hugo and its module tooling, run in a GitHub repository from Go.
---

`hugorepo` is a Go package for tools that look after many Hugo modules and themes, such as
[`devtool`](https://github.com/MarkRosemaker/devtool), which maintains every repository of a portfolio. Such a
repository is a Go module for Hugo's sake, and holds templates, assets and configuration rather than Go code: `go vet`
and `go test` have nothing to do there.

It runs Hugo and its module tooling in a repository opened with [`ghrepo`](https://github.com/MarkRosemaker/ghrepo), or in
any checkout that can run a command, as [`gorepo`](https://github.com/MarkRosemaker/gorepo) runs Go's.
