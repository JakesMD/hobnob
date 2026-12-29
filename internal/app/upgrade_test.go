package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// captureStdout swaps os.Stdout for the duration of f and returns everything
// written to it. Unlike the old internal/runner helper this drains
// concurrently, so it can't deadlock once output exceeds the pipe buffer.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	orig := os.Stdout
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		done <- buf.String()
	}()

	f()

	os.Stdout = orig
	w.Close()
	return <-done
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdirAll(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// tarball is a release archive holding one hobnob entry.
func tarball(t *testing.T, binary string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "hobnob", Mode: 0o755, Size: int64(len(binary)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(binary)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// serveRelease serves archive as tag's release, behind a latest/download
// redirect like GitHub's, and points --upgrade at it.
func serveRelease(t *testing.T, tag string, status int, archive []byte) {
	t.Helper()
	name := "hobnob_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	mux := http.NewServeMux()
	mux.HandleFunc("/latest/download/"+name, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/download/"+tag+"/"+name, http.StatusFound)
	})
	mux.HandleFunc("/download/"+tag+"/"+name, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write(archive)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	t.Setenv("HOBNOB_UPGRADE_URL", srv.URL+"/latest/download")
}

// installedBinary is a stand-in for the running hobnob, which --upgrade
// replaces.
func installedBinary(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "hobnob")
	writeFile(t, exe, "old")
	t.Setenv("HOBNOB_EXE", exe)
	return exe
}

func TestUpgradeReplacesTheRunningBinary(t *testing.T) {
	// given a newer release, when --upgrade runs, then the running binary is
	// replaced by the release's, executable (why: upgrading is only swapping
	// the binary; the shell setup is --setup's)
	// Arrange
	exe := installedBinary(t)
	serveRelease(t, "v1.5.0", http.StatusOK, tarball(t, "new"))

	// Act
	var runErr error
	captureStdout(t, func() {
		runErr = New("v1.4.0").Run(context.Background(), []string{"--upgrade"})
	})

	// Assert
	if runErr != nil {
		t.Fatalf("expected success, got: %v", runErr)
	}
	got, err := os.ReadFile(exe)
	if err != nil || string(got) != "new" {
		t.Fatalf("binary is %q (%v), want the release's", got, err)
	}
	if info, _ := os.Stat(exe); info.Mode().Perm()&0o111 == 0 {
		t.Errorf("binary is not executable: %v", info.Mode())
	}
}

// Mutation: leave the versions off app.upgradedMessage
func TestUpgradeWritesInTheLogsStyle(t *testing.T) {
	// given --upgrade, when it succeeds, then its lines lead with "hobnob"
	// and end with the versions it went between (why: the upgrade reads like
	// any other run)
	// Arrange
	installedBinary(t)
	serveRelease(t, "v1.5.0", http.StatusOK, tarball(t, "new"))

	// Act
	out := captureStdout(t, func() {
		_ = New("v1.4.0").Run(context.Background(), []string{"--upgrade"})
	})

	// Assert
	want := "hobnob » downloading hobnob_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz…\nhobnob ✓ upgraded v1.4.0 → v1.5.0\n"
	if out != want {
		t.Errorf("expected %q, got %q", want, out)
	}
}

func TestUpgradeFailures(t *testing.T) {
	// given a download that goes wrong, when upgrading, then the upgrade
	// fails and the old binary stays (why: an upgrade must never report
	// success it didn't achieve, or leave no hobnob behind)
	cases := []struct {
		name    string
		status  int
		archive func(t *testing.T) []byte
		want    string
	}{
		{"given no release for this platform, when upgrading, then it says so (why: macOS on Intel has no build)", http.StatusNotFound, func(*testing.T) []byte { return nil }, "no release for " + runtime.GOOS + "/" + runtime.GOARCH},
		{"given a server error, when upgrading, then it names the status (why: the reason must reach the user)", http.StatusBadGateway, func(*testing.T) []byte { return nil }, "HTTP 502"},
		{"given an archive without hobnob, when upgrading, then it fails (why: an empty file must not replace the binary)", http.StatusOK, func(t *testing.T) []byte {
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			_ = tar.NewWriter(gz).Close()
			_ = gz.Close()
			return buf.Bytes()
		}, "no hobnob binary"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			exe := installedBinary(t)
			serveRelease(t, "v1.5.0", tc.status, tc.archive(t))

			// Act
			err := selfUpgrade("v1.4.0")

			// Assert
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("expected error containing %q, got: %v", tc.want, err)
			}
			if got, _ := os.ReadFile(exe); string(got) != "old" {
				t.Errorf("old binary was replaced with %q", got)
			}
		})
	}
}
