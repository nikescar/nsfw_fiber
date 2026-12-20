package nsfwfiber

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// modelDownloadClient has a generous timeout for the ~90 MB model file.
var modelDownloadClient = &http.Client{Timeout: 10 * time.Minute}

// ensureModel downloads the model from url to path if path doesn't exist.
// Uses a temp file + atomic rename so a partial download never leaves a corrupt file.
func ensureModel(path, url string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}

	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create model dir: %w", err)
	}

	resp, err := modelDownloadClient.Get(url) //nolint:gosec — URL comes from trusted config
	if err != nil {
		return fmt.Errorf("download model: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download model: HTTP %d from %s", resp.StatusCode, url)
	}

	tmp, err := os.CreateTemp(dir, "nsfw_model_*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpPath) // no-op after successful rename
	}()

	if _, err = io.Copy(tmp, resp.Body); err != nil {
		return fmt.Errorf("write model: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("flush model: %w", err)
	}

	if err = os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("install model: %w", err)
	}
	return nil
}
