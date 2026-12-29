package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDesktopReleaseVersion(t *testing.T) {
	for _, tc := range []struct {
		tag  string
		want int
	}{
		{"app-v1.9.1", 0}, {"app-v1.10.0", -1}, {"app-v1.8.9", 1},
	} {
		version, err := releaseVersion(tc.tag)
		if err != nil || compareSemver("1.9.1", version) != tc.want {
			t.Errorf("%s: %s, %v", tc.tag, version, err)
		}
	}
	for _, tag := range []string{"v2.0.0", "app-v", "app-v1.2.3-rc1"} {
		if _, err := releaseVersion(tag); err == nil {
			t.Errorf("accepted %s", tag)
		}
	}
}

func TestApplyUpdateArchiveReplacesAndRestartsTemporaryApp(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("desktop archive replacement uses macOS ditto and only runs on macOS")
	}
	root := t.TempDir()
	app := filepath.Join(root, "muse-tv.app")
	oldExecutable := filepath.Join(app, "Contents", "MacOS", "muse-tv")
	if err := os.MkdirAll(filepath.Dir(oldExecutable), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldExecutable, []byte("version 1.11.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	userData := filepath.Join(root, "user-data", "project.json")
	if err := os.MkdirAll(filepath.Dir(userData), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userData, []byte("keep this data"), 0o600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "update.zip")
	createUpdateZip(t, archivePath, "muse-tv.app/Contents/MacOS/muse-tv", []byte("version 1.11.1"))

	verified, restarted := false, false
	err := applyUpdateArchive(archivePath, app, func(next string) error {
		verified = true
		data, err := os.ReadFile(filepath.Join(next, "Contents", "MacOS", "muse-tv"))
		if err != nil || string(data) != "version 1.11.1" {
			return fmt.Errorf("unexpected staged app: %q (%v)", data, err)
		}
		return nil
	}, func(path string) error {
		restarted = true
		if path != app {
			return fmt.Errorf("restart path = %q, want %q", path, app)
		}
		data, err := os.ReadFile(filepath.Join(path, "Contents", "MacOS", "muse-tv"))
		if err != nil || string(data) != "version 1.11.1" {
			return fmt.Errorf("restarted app did not contain update: %q (%v)", data, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !verified || !restarted {
		t.Fatalf("verify=%t restarted=%t", verified, restarted)
	}
	if data, err := os.ReadFile(userData); err != nil || string(data) != "keep this data" {
		t.Fatalf("user data changed: %q (%v)", data, err)
	}
}

func createUpdateZip(t *testing.T, path, name string, data []byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(name)
	if err == nil {
		_, err = w.Write(data)
	}
	if closeErr := zw.Close(); err == nil {
		err = closeErr
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestDownloadUpdateSlowStreamHasNoTotalTimeout(t *testing.T) {
	const chunkSize = 256 * 1024
	data := bytesOf(3 * 1024 * 1024)
	for _, rateMB := range []float64{0.3, 0.5} {
		t.Run(fmt.Sprintf("%.1f_MBps", rateMB), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", strconv.Itoa(len(data)))
				for offset := 0; offset < len(data); offset += chunkSize {
					end := min(offset+chunkSize, len(data))
					_, _ = w.Write(data[offset:end])
					w.(http.Flusher).Flush()
					time.Sleep(time.Duration(float64(chunkSize) / (rateMB * 1024 * 1024) * float64(time.Second)))
				}
			}))
			defer server.Close()

			started := time.Now()
			path, err := downloadUpdate(server.URL, int64(len(data)), digestOf(data), time.Second, 1, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer os.Remove(path)
			minimum := time.Duration(float64(len(data)) / (rateMB * 1024 * 1024) * 0.7 * float64(time.Second))
			if elapsed := time.Since(started); elapsed < minimum {
				t.Fatalf("slow transfer %.1f MB/s finished too quickly: %s < %s", rateMB, elapsed, minimum)
			}
		})
	}
}

func TestCheckUpdateReportsAssetSizeAndDigest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"tag_name":"app-v1.11.2","html_url":"https://github.com/museav-ai/muse-tv/releases/tag/app-v1.11.2","body":"notes","assets":[{"name":"muse-tv-1.11.2-darwin-arm64.zip","digest":"sha256:%s","size":303000000,"browser_download_url":"https://github.com/museav-ai/muse-tv/releases/download/app-v1.11.2/muse-tv-1.11.2-darwin-arm64.zip"}]}`, strings.Repeat("a", 64))
	}))
	defer server.Close()
	previous := museTVRepoAPI
	museTVRepoAPI = server.URL
	defer func() { museTVRepoAPI = previous }()

	info, err := (&App{}).CheckUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if info["update_available"] != true {
		t.Fatalf("unexpected update metadata: %#v", info)
	}
	if runtime.GOOS == "darwin" {
		if info["asset_size"] != int64(303000000) || info["asset_digest"] != "sha256:"+strings.Repeat("a", 64) {
			t.Fatalf("unexpected macOS update metadata: %#v", info)
		}
	} else if info["asset_url"] != "" || info["asset_size"] != int64(0) || info["asset_digest"] != "" {
		t.Fatalf("non-macOS platform unexpectedly selected a macOS asset: %#v", info)
	}
}

func TestDownloadUpdateResumesAfterDisconnect(t *testing.T) {
	data := bytesOf(2 * 1024 * 1024)
	var requests atomic.Int32
	var resumed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			conn, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = fmt.Fprintf(rw, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n", len(data))
			_, _ = rw.Write(data[:len(data)/2])
			_ = rw.Flush()
			_ = conn.Close()
			return
		}
		rangeValue := r.Header.Get("Range")
		if rangeValue != "bytes="+strconv.Itoa(len(data)/2)+"-" {
			t.Errorf("expected resumed Range header, got %q", rangeValue)
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		resumed.Store(true)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", len(data)/2, len(data)-1, len(data)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(data[len(data)/2:])
	}))
	defer server.Close()

	path, err := downloadUpdate(server.URL, int64(len(data)), digestOf(data), time.Second, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	if !resumed.Load() {
		t.Fatal("download did not resume after the connection closed")
	}
}

func TestDownloadUpdateFailsOnLongIdle(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Length", "4")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		time.Sleep(150 * time.Millisecond)
		_, _ = io.WriteString(w, "data")
	}))
	defer server.Close()

	if _, err := downloadUpdate(server.URL, 4, digestOf([]byte("data")), 40*time.Millisecond, 2, nil); err == nil || !strings.Contains(err.Error(), "连续 2 次") {
		t.Fatalf("expected clear idle timeout error, got %v", err)
	}
	if requests.Load() != 2 {
		t.Fatalf("expected two bounded retries, got %d", requests.Load())
	}
}

func TestDownloadUpdateRejectsCorruptFile(t *testing.T) {
	want := []byte("verified update payload")
	corrupt := append([]byte(nil), want...)
	corrupt[0] ^= 0xff
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(corrupt)
	}))
	defer server.Close()

	if _, err := downloadUpdate(server.URL, int64(len(want)), digestOf(want), time.Second, 1, nil); err == nil || !strings.Contains(err.Error(), "SHA256 不匹配") {
		t.Fatalf("expected SHA256 rejection, got %v", err)
	}
}

func TestDownloadUpdateRejectsWrongSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "short")
	}))
	defer server.Close()
	if _, err := downloadUpdate(server.URL, 10, digestOf([]byte("short.....")), time.Second, 1, nil); err == nil || !strings.Contains(err.Error(), "连接提前结束") {
		t.Fatalf("expected size rejection, got %v", err)
	}
}

func bytesOf(size int) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i * 31)
	}
	return data
}

func digestOf(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
