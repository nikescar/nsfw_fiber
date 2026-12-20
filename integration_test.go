//go:build integration

package nsfwfiber

import (
	"image"
	"image/color"
	"os"
	"testing"
)

// integration tests require:
//   ORT_LIB_PATH=<path/to/onnxruntime.so>  (or platform equivalent)
//   model.onnx in the working directory (download once: go test -run TestDetector_integration)
//
// Run: go test -tags integration -race -v ./...

func TestDetector_neutralImage(t *testing.T) {
	requireORT(t)
	requireModel(t)

	det, err := NewDetector("model.onnx")
	if err != nil {
		t.Fatalf("NewDetector: %v", err)
	}
	defer det.Close()

	img := solidImage(64, 64, color.RGBA{R: 120, G: 180, B: 220, A: 255})
	scores, err := det.Predict(img)
	if err != nil {
		t.Fatalf("Predict: %v", err)
	}
	t.Logf("scores: drawings=%.4f hentai=%.4f neutral=%.4f porn=%.4f sexy=%.4f nsfw=%.4f",
		scores.Drawings, scores.Hentai, scores.Neutral, scores.Porn, scores.Sexy, scores.NSFWScore())

	// A solid-colour image should not score as highly explicit content.
	if scores.NSFWScore() >= 0.5 {
		t.Errorf("expected NSFWScore < 0.5 for a solid-colour image, got %.4f", scores.NSFWScore())
	}
}

func TestDetector_closeTwice(t *testing.T) {
	requireORT(t)
	requireModel(t)

	det, err := NewDetector("model.onnx")
	if err != nil {
		t.Fatalf("NewDetector: %v", err)
	}
	det.Close()
	det.Close() // must not panic
}

func TestDetector_predictAfterClose(t *testing.T) {
	requireORT(t)
	requireModel(t)

	det, err := NewDetector("model.onnx")
	if err != nil {
		t.Fatalf("NewDetector: %v", err)
	}
	det.Close()

	img := solidImage(10, 10, color.RGBA{R: 100, G: 100, B: 100, A: 255})
	_, err = det.Predict(img)
	if err == nil {
		t.Error("expected error from Predict on closed Detector")
	}
}

// --- helpers ---

func requireORT(t *testing.T) {
	t.Helper()
	libPath := os.Getenv("ORT_LIB_PATH")
	if libPath == "" {
		libPath = ortLibPath()
	}
	if _, err := os.Stat(libPath); err != nil {
		t.Skipf("ORT library not found (%s): set ORT_LIB_PATH to run integration tests", libPath)
	}
}

func requireModel(t *testing.T) {
	t.Helper()
	if _, err := os.Stat("model.onnx"); err != nil {
		t.Skip("model.onnx not found: download it first (go test -run TestEnsureModel ./...)")
	}
}

func solidImage(w, h int, c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}
