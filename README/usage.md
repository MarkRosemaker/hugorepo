```sh
go get github.com/MarkRosemaker/hugorepo
```

This rewrites what Hugo has deprecated in a module, and pushes the result if its example site still builds:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/MarkRosemaker/ghrepo"
	"github.com/MarkRosemaker/hugorepo"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: fix <owner> <name>")
	}

	if err := fix(context.Background(), os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}

func fix(ctx context.Context, owner, name string) error {
	// the clone is made in repos/<owner>/<name>, or reused where it is there
	s := ghrepo.NewService(ctx, os.Getenv("GITHUB_TOKEN"),
		ghrepo.WithBaseDir("repos"), ghrepo.MakeDirAll, ghrepo.CloneGit)

	clone, err := s.NewRepository(ctx, owner, name)
	if err != nil {
		return err
	}

	if err := clone.Pull(ctx); err != nil {
		return err
	}

	if ok, err := hugorepo.IsHugo(clone); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("%s is no Hugo module or theme", clone)
	}

	repo := hugorepo.Repository{Checkout: clone} // Hugo: "" runs the hugo on PATH

	if err := repo.Fix(); err != nil {
		return err
	}

	coverage, err := repo.BuildCover(ctx)
	if err != nil {
		return err
	}

	log.Printf("%s: %.1f%% of the templates used", clone, coverage)

	if err := clone.CommitAll("fix what Hugo deprecated"); err != nil {
		return err
	}

	return clone.Push(ctx)
}
```

Everything it does:

```go
role, err := repo.Role(clone.Name())     // hugorepo.RoleModule or hugorepo.RoleTheme
deps, err := repo.Dependencies()         // go.mod's requires and the config's imports
err = repo.Fix()                         // rewrite what Hugo deprecated in the templates and configuration
err = repo.Format(ctx)                   // gotmplfmt the templates, rendering what they did
problems, err := repo.Vet(ctx)           // tmplkit's vet of templates and pages, with the modules Hugo resolves
problems, err = repo.Lint(ctx)           // tmplkit's lint: each partial and render hook starts with its contract
err = repo.MigrateSass(ctx)              // rewrite what Dart Sass deprecated in the stylesheets
err = repo.UpdateDependencies(ctx)       // hugo mod get -u ./... until settled, tidy, vendor, npm locks
coverage, err := repo.BuildCover(ctx)    // strict build of exampleSite, template coverage, golden output
err = repo.WriteGolden(ctx)              // write the golden output of exampleSite and testdata/*.txtar
err = repo.BuildSite(ctx, dest)          // build a site into dest as it is served, in a copy of the repository
```

`hugo` has to be installed, and so do `gotmplfmt` for `Format`, `sass-migrator` for `MigrateSass`, and `npm` where the
repository or its example site uses npm packages.
