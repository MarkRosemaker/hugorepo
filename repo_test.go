package hugorepo

import "testing"

func TestIsHugoRepo(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"a module with a configuration", map[string]string{
			"go.mod":                      "module example.com/m\n",
			"config/_default/config.yaml": "module:\n  imports: []\n",
		}, true},
		{"a module with only layouts", map[string]string{
			"go.mod":                  "module example.com/m\n",
			"layouts/partials/x.html": "x",
			"exampleSite/hugo.toml":   "",
		}, true},
		{"a module with only assets", map[string]string{
			"go.mod":        "module example.com/m\n",
			"assets/x.scss": "",
		}, true},
		{"a module with hugo.toml at its root", map[string]string{
			"go.mod":    "module example.com/m\n",
			"hugo.toml": "",
		}, true},
		{"Go code", map[string]string{
			"go.mod":                  "module example.com/m\n",
			"layouts/partials/x.html": "x",
			"tool/main.go":            "package main\n",
		}, false},
		{"Go code only in vendored modules", map[string]string{
			"go.mod":                     "module example.com/m\n",
			"layouts/partials/x.html":    "x",
			"_vendor/example.com/x/x.go": "package x\n",
			"node_modules/y/y.go":        "package y\n",
		}, true},
		{"no go.mod", map[string]string{
			"layouts/partials/x.html": "x",
		}, false},
		{"a Go module and nothing Hugo would read", map[string]string{
			"go.mod":    "module example.com/m\n",
			"README.md": "",
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := newTestRepo(t, "module-x", tc.files).IsHugoRepo()
			if err != nil {
				t.Fatal(err)
			}

			if got != tc.want {
				t.Errorf("IsHugoRepo() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRole(t *testing.T) {
	for _, tc := range []struct {
		name, repo string
		files      map[string]string
		want       Role
	}{
		{"a module", "module-x", nil, RoleModule},
		{"named as a theme", "theme-x", nil, RoleTheme},
		{"with a theme.toml", "minimal", map[string]string{"theme.toml": "name = \"Minimal\"\n"}, RoleTheme},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := newTestRepo(t, tc.repo, tc.files).Role()
			if err != nil {
				t.Fatal(err)
			}

			if got != tc.want {
				t.Errorf("Role() = %q, want %q", got, tc.want)
			}
		})
	}
}
