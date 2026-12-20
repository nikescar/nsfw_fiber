//go:build integration

package nsfwfiber

import (
	"image"
	"image/color"
	_ "image/jpeg"
	"os"
	"testing"
)

// integration tests require:
//   ORT_LIB_PATH=<path/to/onnxruntime.so>  (or platform equivalent)
//   model.onnx in the working directory (download once: go test -run TestDetector_integration)
//
// Run: go test -tags integration -race -v ./...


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

func TestDetector_realImage_eye(t *testing.T) {
	requireORT(t)
	requireModel(t)

	det, err := NewDetector("model.onnx")
	if err != nil {
		t.Fatalf("NewDetector: %v", err)
	}
	defer det.Close()

	img := loadImage(t, "eye.jpg")
	scores, err := det.Predict(img)
	if err != nil {
		t.Fatalf("Predict: %v", err)
	}
	t.Logf("eye.jpg: drawings=%.4f hentai=%.4f neutral=%.4f porn=%.4f sexy=%.4f nsfw=%.4f",
		scores.Drawings, scores.Hentai, scores.Neutral, scores.Porn, scores.Sexy, scores.NSFWScore())

	if scores.NSFWScore() >= 0.5 {
		t.Errorf("expected NSFWScore < 0.5 for eye.jpg, got %.4f", scores.NSFWScore())
	}
}

func TestDetector_realImage_bird(t *testing.T) {
	requireORT(t)
	requireModel(t)

	det, err := NewDetector("model.onnx")
	if err != nil {
		t.Fatalf("NewDetector: %v", err)
	}
	defer det.Close()

	img := loadImage(t, "bird.jpg")
	scores, err := det.Predict(img)
	if err != nil {
		t.Fatalf("Predict: %v", err)
	}
	t.Logf("bird.jpg: drawings=%.4f hentai=%.4f neutral=%.4f porn=%.4f sexy=%.4f nsfw=%.4f",
		scores.Drawings, scores.Hentai, scores.Neutral, scores.Porn, scores.Sexy, scores.NSFWScore())

	if scores.NSFWScore() >= 0.5 {
		t.Errorf("expected NSFWScore < 0.5 for bird.jpg, got %.4f", scores.NSFWScore())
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

func loadImage(t *testing.T, path string) image.Image {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Skipf("%s not found: provide the file to run this test", path)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}
