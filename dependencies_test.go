package hugorepo

import (
	"strings"
	"testing"
)

func TestDependencies(t *testing.T) {
	t.Run("go.mod's requires, then imports go.mod lacks", func(t *testing.T) {
		// theme-docsy's state: it imports font-font-awesome but does not require it.
		repo := newTestRepo(t, "theme-docsy", map[string]string{
			"go.mod": `module github.com/faetools/theme-docsy

go 1.23.2

require (
	github.com/faetools/module-base v0.0.0-20241224010110-7c23f3b7a8aa // indirect
	github.com/faetools/module-jquery v0.0.0-20241221194457-162b1a08f39c // indirect
)
`,
			"config/_default/config.yaml": `module:
  imports:
    - path: github.com/faetools/module-base
    - path: github.com/faetools/font-font-awesome
    - path: github.com/faetools/module-jquery
`,
		})

		deps, err := repo.Dependencies()
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, d := range deps {
			got = append(got, d.Mod.String())
		}

		want := []string{
			"github.com/faetools/module-base@v0.0.0-20241224010110-7c23f3b7a8aa",
			"github.com/faetools/module-jquery@v0.0.0-20241221194457-162b1a08f39c",
			"github.com/faetools/font-font-awesome",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("Dependencies() =\n  %q\nwant\n  %q", got, want)
		}
	})

	t.Run("no go.mod", func(t *testing.T) {
		if _, err := newTestRepo(t, "module-x", nil).Dependencies(); err == nil {
			t.Error("want an error")
		}
	})
}
