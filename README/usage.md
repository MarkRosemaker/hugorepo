```go
if ok, err := hugorepo.IsHugo(clone); err != nil || !ok { // clone is a *ghrepo.Repository
	return err
}

repo := hugorepo.Repository{Checkout: clone} // Hugo: "" runs the hugo on PATH

role, err := repo.Role(clone.Name())     // hugorepo.RoleModule or hugorepo.RoleTheme
deps, err := repo.Dependencies()         // go.mod's requires and the config's imports
err = repo.Fix()                         // rewrite what Hugo deprecated in the templates and configuration
err = repo.Format(ctx)                   // gotmplfmt the templates, rendering what they did
problems, err := repo.Vet(ctx)           // tmplkit's vet of templates and pages, with the modules Hugo resolves
problems, err = repo.Lint(ctx)           // tmplkit's lint: each partial and render hook starts with its contract
err = repo.MigrateSass(ctx)              // rewrite what Dart Sass deprecated in the stylesheets
err = repo.UpdateDependencies(ctx)       // hugo mod get -u ./..., tidy, vendor, npm locks
coverage, err := repo.BuildCover(ctx)    // strict build of exampleSite, template coverage, golden output
err = repo.WriteGolden(ctx)              // write the golden output of exampleSite and testdata/*.txtar
```
