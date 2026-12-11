```go
if ok, err := hugorepo.IsHugo(clone); err != nil || !ok { // clone is a *ghrepo.Repository
	return err
}

repo := hugorepo.Repository{Checkout: clone} // Hugo: "" runs the hugo on PATH

role, err := repo.Role(clone.Name())     // hugorepo.RoleModule or hugorepo.RoleTheme
deps, err := repo.Dependencies()         // go.mod's requires and the config's imports
err = repo.UpdateDependencies(ctx)       // hugo mod get -u ./..., tidy, vendor
coverage, err := repo.BuildCover(ctx)    // strict build of exampleSite, template coverage
```
