// Package nsfwfiber provides a GoFiber middleware for NSFW image detection
// using the gantman/nsfw_model converted to ONNX format.
// The ONNX model is downloaded automatically on first use.
package nsfwfiber

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"sync"

	"github.com/gofiber/fiber/v2"
)

// Config configures the NSFW detection middleware.
type Config struct {
	// ModelPath is the local path to model.onnx. Defaults to "model.onnx".
	ModelPath string
	// ModelURL is the download URL when ModelPath does not exist.
	ModelURL string
	// Threshold is the combined NSFW score (hentai+porn+sexy) to reject. Default 0.8.
	Threshold float32
	// FormField is the multipart form field containing the image. Default "file".
	FormField string
	// AddHeaders adds X-NSFW-* response headers with per-category scores.
	AddHeaders bool
	// Predictor overrides the default ONNX Detector. Useful for testing.
	Predictor Predictor
	// Next skips the middleware when it returns true.
	Next func(*fiber.Ctx) bool
}

// DefaultConfig is the default Config.
var DefaultConfig = Config{
	ModelPath:  "model.onnx",
	ModelURL:   "https://github.com/iola1999/nsfw-detect-onnx/releases/download/v1.0.0/model.onnx",
	Threshold:  0.8,
	FormField:  "file",
	AddHeaders: true,
}

// New returns a Fiber middleware that blocks requests containing NSFW images.
// The ONNX model is downloaded on the first request if not present on disk.
// Initialization is retried on each request until it succeeds.
func New(cfg ...Config) fiber.Handler {
	c := DefaultConfig
	if len(cfg) > 0 {
		if cfg[0].ModelPath != "" {
			c.ModelPath = cfg[0].ModelPath
		}
		if cfg[0].ModelURL != "" {
			c.ModelURL = cfg[0].ModelURL
		}
		if cfg[0].Threshold > 0 {
			c.Threshold = cfg[0].Threshold
		}
		if cfg[0].FormField != "" {
			c.FormField = cfg[0].FormField
		}
		c.AddHeaders = cfg[0].AddHeaders
		if cfg[0].Predictor != nil {
			c.Predictor = cfg[0].Predictor
		}
		if cfg[0].Next != nil {
			c.Next = cfg[0].Next
		}
	}

	var (
		mu    sync.RWMutex
		det   *Detector
		ready bool
	)

	// getPredictor returns the injected predictor or lazily initialises the real Detector.
	// Retried on each failure so a transient error (network blip, missing lib) is recoverable.
	getPredictor := func() (Predictor, error) {
		if c.Predictor != nil {
			return c.Predictor, nil
		}
		// Fast path: already initialised.
		mu.RLock()
		if ready {
			d := det
			mu.RUnlock()
			return d, nil
		}
		mu.RUnlock()
		// Slow path: initialise.
		mu.Lock()
		defer mu.Unlock()
		if ready {
			return det, nil // another goroutine beat us
		}
		if err := ensureModel(c.ModelPath, c.ModelURL); err != nil {
			return nil, fmt.Errorf("download model: %w", err)
		}
		d, err := NewDetector(c.ModelPath)
		if err != nil {
			return nil, fmt.Errorf("load detector: %w", err)
		}
		det = d
		ready = true
		return det, nil
	}

	return func(ctx *fiber.Ctx) error {
		if c.Next != nil && c.Next(ctx) {
			return ctx.Next()
		}

		p, err := getPredictor()
		if err != nil {
			return fmt.Errorf("nsfw middleware: %w", err)
		}

		fh, err := ctx.FormFile(c.FormField)
		if err != nil {
			return ctx.Next()
		}

		f, err := fh.Open()
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "cannot open uploaded file")
		}
		defer f.Close()

		img, _, err := image.Decode(f)
		if err != nil {
			return ctx.Next() // not a decodable image — pass through
		}

		scores, err := p.Predict(img)
		if err != nil {
			return fmt.Errorf("nsfw detect: %w", err)
		}

		if c.AddHeaders {
			ctx.Set("X-NSFW-Score", fmt.Sprintf("%.4f", scores.NSFWScore()))
			ctx.Set("X-NSFW-Drawings", fmt.Sprintf("%.4f", scores.Drawings))
			ctx.Set("X-NSFW-Neutral", fmt.Sprintf("%.4f", scores.Neutral))
			ctx.Set("X-NSFW-Hentai", fmt.Sprintf("%.4f", scores.Hentai))
			ctx.Set("X-NSFW-Porn", fmt.Sprintf("%.4f", scores.Porn))
			ctx.Set("X-NSFW-Sexy", fmt.Sprintf("%.4f", scores.Sexy))
		}

		if scores.NSFWScore() >= c.Threshold {
			return fiber.NewError(fiber.StatusForbidden, "NSFW content detected")
		}

		return ctx.Next()
	}
}
