# Google Fonts

`googlefont.go` calls Google Fonts' CSS API, `fonts.googleapis.com/css2`,
itself: the one call here not made through a library. The API serves
stylesheets for browsers, not JSON, and Google has no Go client for it. Its Web
Fonts Developer API, which has one, needs a key and serves each variant whole,
every script in one file, where the CSS API serves a file per subset.

Its tests answer as Google does, from a server of their own: the repository's
`fonts` field points `UpdateGoogleFont` at it.
