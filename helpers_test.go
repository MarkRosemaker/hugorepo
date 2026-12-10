package hugorepo

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MarkRosemaker/ghrepo"
	"github.com/google/go-github/v80/github"
	"github.com/spf13/afero"
)

// newTestRepo returns a fresh git repository named test/name in a temporary
// directory, holding files, with git's configuration and HOME kept away from
// it.
func newTestRepo(t *testing.T, name string, files map[string]string) Repository {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	ctx := t.Context()

	repo, err := ghrepo.NewService(ctx, "").NewRepository(
		ctx, "test", name,
		ghrepo.WithGithubRepo(&github.Repository{
			Name:  new(name),
			Owner: &github.User{Login: new("test")},
		}),
		ghrepo.WithBaseDir(t.TempDir()),
		ghrepo.MakeDirAll,
		ghrepo.InitGit,
		ghrepo.CreateRemote,
	)
	if err != nil {
		t.Fatal(err)
	}

	writeFiles(t, repo, files)

	return Repository{Repository: repo}
}

func writeFiles(t *testing.T, fsys afero.Fs, files map[string]string) {
	t.Helper()

	for name, content := range files {
		if err := fsys.MkdirAll(path.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := afero.WriteFile(fsys, name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, fsys afero.Fs, name string) string {
	t.Helper()

	data, err := afero.ReadFile(fsys, name)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// fakeTool writes an executable shell script and returns its path. Each run
// appends its arguments, one line, to the log the second return names.
func fakeTool(t *testing.T, name, script string) (bin, log string) {
	t.Helper()

	dir := t.TempDir()
	bin = filepath.Join(dir, name)
	log = filepath.Join(dir, "log")

	body := "#!/bin/sh\necho \"$*\" >> " + log + "\n" + script
	if err := os.WriteFile(bin, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	return bin, log
}

// onPath puts the folder of bin first on PATH.
func onPath(t *testing.T, bin string) {
	t.Helper()

	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// calls returns the runs a fake tool logged, one per line.
func calls(t *testing.T, log string) []string {
	t.Helper()

	data, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		t.Fatal(err)
	}

	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}
