package hugorepo

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/mod/semver"
)

// releases is where Hugo's releases are downloaded from.
var releases = "https://github.com/gohugoio/hugo/releases/download"

// maxArchive is the most a release archive is read to; Hugo's is about a
// tenth of it.
const maxArchive = 512 << 20

// Install downloads Hugo's release at version, such as "v0.172.0", checks
// it against the checksums published with the release, and unpacks its
// binary as dir/hugo-<version>/hugo, returning that path. A binary already
// there is returned as it is.
//
// Hugo publishes an archive for Linux, which is where it is installed; on
// another system it says so, and Hugo is to be installed some other way.
func Install(ctx context.Context, version, dir string) (string, error) {
	if !semver.IsValid(version) {
		return "", fmt.Errorf("version %q of Hugo is not a version such as v0.172.0", version)
	}

	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		return "", fmt.Errorf("no release archive of Hugo for %s/%s: install it another way",
			runtime.GOOS, runtime.GOARCH)
	}

	bin := filepath.Join(dir, "hugo-"+version, "hugo")
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	v := strings.TrimPrefix(version, "v")
	base := releases + "/" + version + "/"
	archive := fmt.Sprintf("hugo_extended_%s_linux-%s.tar.gz", v, runtime.GOARCH)

	sums, err := download(ctx, base+fmt.Sprintf("hugo_%s_checksums.txt", v))
	if err != nil {
		return "", err
	}

	want, err := checksum(sums, archive)
	if err != nil {
		return "", err
	}

	data, err := download(ctx, base+archive)
	if err != nil {
		return "", err
	}

	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != want {
		return "", fmt.Errorf("%s does not match the release's checksum", archive)
	}

	if err := unpack(data, bin); err != nil {
		return "", fmt.Errorf("unpacking %s: %w", archive, err)
	}

	return bin, nil
}

// download returns what url serves.
func download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s: %s", url, resp.Status)
	}

	return io.ReadAll(io.LimitReader(resp.Body, maxArchive))
}

// checksum returns the SHA-256 checksum the release's checksums list for
// file.
func checksum(sums []byte, file string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		if sum, name, ok := strings.Cut(sc.Text(), "  "); ok && name == file {
			return sum, nil
		}
	}

	if err := sc.Err(); err != nil {
		return "", err
	}

	return "", fmt.Errorf("the release's checksums list none for %s", file)
}

// unpack writes the hugo binary in the gzipped tar archive data to bin,
// whole or not at all.
func unpack(data []byte, bin string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}

	tr := tar.NewReader(gz)

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("the archive holds no hugo binary")
		} else if err != nil {
			return err
		}

		if hdr.Typeflag == tar.TypeReg && hdr.Name == "hugo" {
			break
		}
	}

	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		return err
	}

	f, err := os.CreateTemp(filepath.Dir(bin), ".hugo-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()

	if _, err := io.Copy(f, tr); err != nil {
		_ = f.Close()
		return err
	}

	if err := f.Chmod(0o755); err != nil {
		_ = f.Close()
		return err
	}

	if err := f.Close(); err != nil {
		return err
	}

	return os.Rename(f.Name(), bin)
}
