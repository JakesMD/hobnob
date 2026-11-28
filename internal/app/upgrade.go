package app

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jakesmd/hobnob/internal/cli"
	"github.com/jakesmd/hobnob/internal/tui"
)

// releaseDownloadURL is where the latest release's archives live; GitHub
// redirects it to the tagged release, which is how the upgrade learns the
// version it installed.
const releaseDownloadURL = "https://github.com/jakesmd/hobnob/releases/latest/download"

// selfUpgrade replaces the running binary with the latest release's. It
// leaves the shell setup alone: that is `hobnob --setup`'s job.
func selfUpgrade(from string) error {
	base := os.Getenv("HOBNOB_UPGRADE_URL")
	if base == "" {
		base = releaseDownloadURL
	}
	exe, err := executablePath()
	if err != nil {
		return err
	}
	archive := fmt.Sprintf("hobnob_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	tui.HobnobNote(os.Stdout, "downloading "+archive+"…")
	to, err := replaceBinary(base+"/"+archive, exe)
	if err != nil {
		return err
	}
	tui.HobnobDone(os.Stdout, upgradedMessage(from, to))
	return nil
}

// upgradedMessage names the versions the upgrade went between, or none when
// the download didn't say which release it was.
func upgradedMessage(from, to string) string {
	if to == "" {
		return "upgraded"
	}
	return "upgraded " + cli.DisplayVersion(from) + " → " + to
}

// executablePath is the running binary's real path, or HOBNOB_EXE's
// in tests.
func executablePath() (string, error) {
	if p := os.Getenv("HOBNOB_EXE"); p != "" {
		return p, nil
	}
	p, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate executable: %w", err)
	}
	p, err = filepath.EvalSymlinks(p)
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return p, nil
}

// replaceBinary downloads the archive at url and swaps its hobnob binary in
// for exe, returning the release tag the download was redirected to.
func replaceBinary(url, exe string) (string, error) {
	resp, err := http.Get(url) //nolint:noctx
	if err != nil {
		return "", fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("no release for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}

	// The new binary is written beside the old one, so the rename that swaps
	// them stays on one filesystem and is atomic.
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".hobnob-upgrade-*")
	if err != nil {
		return "", fmt.Errorf("write new binary: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := extractBinary(resp.Body, tmp); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("write new binary: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return "", fmt.Errorf("write new binary: %w", err)
	}
	if err := os.Rename(tmp.Name(), exe); err != nil {
		return "", fmt.Errorf("replace %s: %w", exe, err)
	}
	return releaseTag(resp.Request.URL.Path), nil
}

// extractBinary copies the archive's hobnob entry to w.
func extractBinary(archive io.Reader, w io.Writer) error {
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("read archive: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("read archive: no hobnob binary in it")
		}
		if err != nil {
			return fmt.Errorf("read archive: %w", err)
		}
		if path.Clean(hdr.Name) == "hobnob" && hdr.Typeflag == tar.TypeReg {
			if _, err := io.Copy(w, tr); err != nil { //nolint:gosec // our own release archive
				return fmt.Errorf("read archive: %w", err)
			}
			return nil
		}
	}
}

// releaseTag is the tag in a release download path such as
// /jakesmd/hobnob/releases/download/v1.5.0/hobnob_linux_amd64.tar.gz.
func releaseTag(urlPath string) string {
	tag := path.Base(path.Dir(urlPath))
	if !strings.HasPrefix(tag, "v") {
		return ""
	}
	return tag
}
