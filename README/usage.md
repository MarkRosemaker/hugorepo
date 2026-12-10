```go
repo := hugorepo.Repository{Repository: clone} // clone is a *ghrepo.Repository

hugo, err := hugorepo.Install(ctx, "v0.172.0", cacheDir)
if err != nil {
	return err
}
repo.Hugo = hugo

if ok, err := hugorepo.IsHugo(repo); err != nil || !ok {
	return err
}

role, err := repo.Role()                 // hugorepo.RoleModule or hugorepo.RoleTheme
deps, err := repo.Dependencies()         // go.mod's requires and the config's imports
err = repo.UpdateDependencies(ctx)       // hugo mod get -u ./..., tidy, vendor
coverage, err := repo.BuildCover(ctx)    // strict build of exampleSite, template coverage
```
