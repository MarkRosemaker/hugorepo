package hugorepo

import (
	"slices"
	"strings"
	"testing"
)

func TestImports(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"none", nil, nil},
		{"YAML in config/_default, as every faetools repository has it", map[string]string{
			"config/_default/config.yaml": `module:
  imports:
    - path: github.com/faetools/module-base
    - path: github.com/faetools/module-jquery # a comment
`,
		}, []string{"github.com/faetools/module-base", "github.com/faetools/module-jquery"}},
		{"TOML at the root", map[string]string{
			"hugo.toml": `[module]
[[module.imports]]
path = "example.com/a"
[[module.imports]]
path = "example.com/b"
`,
		}, []string{"example.com/a", "example.com/b"}},
		{"JSON at the root", map[string]string{
			"config.json": `{"module": {"imports": [{"path": "example.com/a"}]}}`,
		}, []string{"example.com/a"}},
		{"a module.yaml in config/_default", map[string]string{
			"config/_default/module.yaml": "imports:\n  - path: example.com/a\n",
			"config/_default/params.yaml": "imports:\n  - path: example.com/not-a-module\n",
		}, []string{"example.com/a"}},
		{"disabled imports are left out", map[string]string{
			"hugo.yaml": "module:\n  imports:\n    - path: example.com/a\n      disable: true\n    - path: example.com/b\n",
		}, []string{"example.com/b"}},
		{"keys in any case, as Hugo reads them", map[string]string{
			"hugo.yaml": "Module:\n  Imports:\n    - Path: example.com/a\n",
		}, []string{"example.com/a"}},
		{"the older theme setting", map[string]string{
			"hugo.toml":                   `theme = "example.com/a, example.com/b"`,
			"config/_default/config.yaml": "theme:\n  - example.com/c\n",
		}, []string{"example.com/a", "example.com/b", "example.com/c"}},
		{"each import once, in the order listed", map[string]string{
			"hugo.yaml":                   "module:\n  imports:\n    - path: example.com/b\n    - path: example.com/a\n",
			"config/_default/module.yaml": "imports:\n  - path: example.com/a\n  - path: example.com/c\n",
		}, []string{"example.com/b", "example.com/a", "example.com/c"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := newTestRepo(t, "module-x", tc.files).Imports()
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(got, tc.want) {
				t.Errorf("Imports() =\n  %q\nwant\n  %q", got, tc.want)
			}
		})
	}

	t.Run("a configuration that does not parse", func(t *testing.T) {
		_, err := newTestRepo(t, "module-x", map[string]string{
			"config/_default/config.yaml": "module: [\n",
		}).Imports()
		if err == nil || !strings.Contains(err.Error(), "config/_default/config.yaml") {
			t.Errorf("err = %v, want one naming the file", err)
		}
	})
}
