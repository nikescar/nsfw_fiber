package nsfwfiber

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEnsureModel(t *testing.T) {
	t.Run("already_exists_skips_download", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "model.onnx")
		if err := os.WriteFile(path, []byte("existing"), 0644); err != nil {
			t.Fatal(err)
		}
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("should not download when file exists")
		}))
		defer ts.Close()

		if err := ensureModel(path, ts.URL); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		content, _ := os.ReadFile(path)
		if string(content) != "existing" {
			t.Error("file was overwritten unexpectedly")
		}
	})

	t.Run("downloads_and_writes_file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "model.onnx")
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("model bytes"))
		}))
		defer ts.Close()

		if err := ensureModel(path, ts.URL); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("model file not created: %v", err)
		}
		if string(content) != "model bytes" {
			t.Errorf("got %q, want %q", content, "model bytes")
		}
	})

	t.Run("non_200_returns_error", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "model.onnx")
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer ts.Close()

		if err := ensureModel(path, ts.URL); err == nil {
			t.Fatal("expected error for HTTP 404")
		}
		if _, err := os.Stat(path); err == nil {
			t.Error("model file should not exist after non-200")
		}
	})

	t.Run("connection_refused_returns_error", func(t *testing.T) {
		orig := modelDownloadClient
		modelDownloadClient = &http.Client{Timeout: 2 * time.Second}
		t.Cleanup(func() { modelDownloadClient = orig })

		dir := t.TempDir()
		path := filepath.Join(dir, "model.onnx")
		if err := ensureModel(path, "http://127.0.0.1:1"); err == nil {
			t.Fatal("expected error for unreachable server")
		}
	})

	t.Run("idempotent", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "model.onnx")
		calls := 0
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("model"))
		}))
		defer ts.Close()

		if err := ensureModel(path, ts.URL); err != nil {
			t.Fatal(err)
		}
		if err := ensureModel(path, ts.URL); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Errorf("expected 1 download, got %d", calls)
		}
	})

	t.Run("atomic_no_tmp_file_on_truncated_body", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "model.onnx")

		// Server sends HTTP 200 with Content-Length 100 but only 7 bytes of body,
		// then closes the connection — causing io.ErrUnexpectedEOF on the client.
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Skip("httptest server does not support hijacking")
			}
			conn, buf, _ := hj.Hijack()
			buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\npartial")
			buf.Flush()
			conn.Close()
		}))
		defer ts.Close()

		orig := modelDownloadClient
		modelDownloadClient = &http.Client{Timeout: 2 * time.Second}
		t.Cleanup(func() { modelDownloadClient = orig })

		_ = ensureModel(path, ts.URL) // error expected; we just check cleanup

		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".tmp") {
				t.Errorf("temp file not cleaned up: %s", e.Name())
			}
		}
		if _, err := os.Stat(path); err == nil {
			t.Error("partial model file should not be present at final path")
		}
	})
}
