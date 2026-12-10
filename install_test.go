package hugorepo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

const fakeBinary = "#!/bin/sh\necho hugo\n"

// release serves Hugo's release v0.1.0 as GitHub does, its checksums giving
// sum for the archive, or the archive's own where sum is empty. It returns
// how many requests it has served.
func release(t *testing.T, sum string) *atomic.Int32 {
	t.Helper()

	if runtime.GOOS != "linux" {
		t.Skip("Hugo publishes release archives for Linux only")
	}

	archive := tarGz(t, map[string]string{"LICENSE": "license", "README.md": "readme", "hugo": fakeBinary})
	name := fmt.Sprintf("hugo_extended_0.1.0_linux-%s.tar.gz", runtime.GOARCH)

	if sum == "" {
		s := sha256.Sum256(archive)
		sum = hex.EncodeToString(s[:])
	}

	sums := "0000  hugo_0.1.0_linux-arm.tar.gz\n" + sum + "  " + name + "\n"

	var requests atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		switch r.URL.Path {
		case "/v0.1.0/" + name:
			_, _ = w.Write(archive)
		case "/v0.1.0/hugo_0.1.0_checksums.txt":
			_, _ = w.Write([]byte(sums))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	old := releases
	releases = srv.URL

	t.Cleanup(func() { releases = old })

	return &requests
}

func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()

	buf := &bytes.Buffer{}
	gz := gzip.NewWriter(buf)
	tw := tar.NewWriter(gz)

	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{
			Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}

		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}

	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}

	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func TestInstall(t *testing.T) {
	t.Run("the release's binary, checked", func(t *testing.T) {
		requests := release(t, "")
		dir := t.TempDir()

		bin, err := Install(t.Context(), "v0.1.0", dir)
		if err != nil {
			t.Fatal(err)
		}

		if want := filepath.Join(dir, "hugo-v0.1.0", "hugo"); bin != want {
			t.Errorf("Install() = %q, want %q", bin, want)
		}

		info, err := os.Stat(bin)
		if err != nil {
			t.Fatal(err)
		}

		if info.Mode().Perm()&0o100 == 0 {
			t.Errorf("%s is not executable: %v", bin, info.Mode())
		}

		if data, _ := os.ReadFile(bin); string(data) != fakeBinary {
			t.Errorf("%s holds %q, want the archive's hugo", bin, data)
		}

		// Installed already, so nothing is downloaded.
		n := requests.Load()

		if again, err := Install(t.Context(), "v0.1.0", dir); err != nil || again != bin {
			t.Errorf("Install() again = %q, %v", again, err)
		}

		if requests.Load() != n {
			t.Error("installing again downloaded the release again")
		}
	})

	t.Run("an archive that does not match its checksum", func(t *testing.T) {
		release(t, strings.Repeat("ab", sha256.Size))
		dir := t.TempDir()

		_, err := Install(t.Context(), "v0.1.0", dir)
		if err == nil || !strings.Contains(err.Error(), "does not match") {
			t.Errorf("err = %v, want a checksum mismatch", err)
		}

		if entries, _ := os.ReadDir(filepath.Join(dir, "hugo-v0.1.0")); len(entries) != 0 {
			t.Errorf("left behind %v", entries)
		}
	})

	t.Run("a release that does not exist", func(t *testing.T) {
		release(t, "")

		_, err := Install(t.Context(), "v0.2.0", t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "404") {
			t.Errorf("err = %v, want the server's 404", err)
		}
	})

	t.Run("not a version", func(t *testing.T) {
		if _, err := Install(t.Context(), "0.1.0", t.TempDir()); err == nil {
			t.Error("want an error for a version without its v")
		}
	})
}
