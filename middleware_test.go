package nsfwfiber

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// stubPredictor is an injected Predictor for unit tests.
type stubPredictor struct {
	scores Scores
	err    error
}

func (s *stubPredictor) Predict(image.Image) (Scores, error) { return s.scores, s.err }

// makePNG returns a 10×10 solid-colour PNG encoded in a buffer.
func makePNG(t *testing.T) *bytes.Buffer {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			img.Set(x, y, color.RGBA{R: 100, G: 150, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return &buf
}

// makeMultipartReq builds a multipart/form-data POST request with one file field.
func makeMultipartReq(t *testing.T, field, filename, ct string, body io.Reader) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, field, filename))
	h.Set("Content-Type", ct)
	fw, err := mw.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(fw, body); err != nil {
		t.Fatal(err)
	}
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

// newApp wraps New(cfg) in a minimal Fiber app for testing.
func newApp(cfg Config) *fiber.App {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Post("/upload", New(cfg), func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})
	return app
}

func TestMiddleware_noFormFile(t *testing.T) {
	app := newApp(Config{Predictor: &stubPredictor{}, AddHeaders: true})
	req := httptest.NewRequest(http.MethodPost, "/upload", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200, got %d", resp.StatusCode)
	}
}

func TestMiddleware_nonImageFile(t *testing.T) {
	app := newApp(Config{Predictor: &stubPredictor{}, AddHeaders: true})
	req := makeMultipartReq(t, "file", "readme.txt", "text/plain", bytes.NewBufferString("not an image"))
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200, got %d", resp.StatusCode)
	}
}

func TestMiddleware_safeImage_200WithHeaders(t *testing.T) {
	stub := &stubPredictor{scores: Scores{Neutral: 0.95, Drawings: 0.05}}
	app := newApp(Config{Predictor: stub, AddHeaders: true, Threshold: 0.8})

	req := makeMultipartReq(t, "file", "img.png", "image/png", makePNG(t))
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200, got %d", resp.StatusCode)
	}
	if resp.Header.Get("X-NSFW-Score") == "" {
		t.Error("X-NSFW-Score header missing")
	}
	if resp.Header.Get("X-NSFW-Neutral") == "" {
		t.Error("X-NSFW-Neutral header missing")
	}
}

func TestMiddleware_nsfwImage_403(t *testing.T) {
	stub := &stubPredictor{scores: Scores{Porn: 0.9}}
	app := newApp(Config{Predictor: stub, AddHeaders: true, Threshold: 0.8})

	req := makeMultipartReq(t, "file", "img.png", "image/png", makePNG(t))
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("want 403, got %d", resp.StatusCode)
	}
}

func TestMiddleware_thresholdEdge_below_200(t *testing.T) {
	stub := &stubPredictor{scores: Scores{Porn: 0.499}}
	app := newApp(Config{Predictor: stub, AddHeaders: false, Threshold: 0.5})

	req := makeMultipartReq(t, "file", "img.png", "image/png", makePNG(t))
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 below threshold, got %d", resp.StatusCode)
	}
}

func TestMiddleware_thresholdEdge_atOrAbove_403(t *testing.T) {
	stub := &stubPredictor{scores: Scores{Porn: 0.5}}
	app := newApp(Config{Predictor: stub, AddHeaders: false, Threshold: 0.5})

	req := makeMultipartReq(t, "file", "img.png", "image/png", makePNG(t))
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("want 403 at threshold, got %d", resp.StatusCode)
	}
}

func TestMiddleware_addHeadersFalse_noXNSFWHeaders(t *testing.T) {
	stub := &stubPredictor{scores: Scores{Neutral: 0.99}}
	app := newApp(Config{Predictor: stub, AddHeaders: false, Threshold: 0.8})

	req := makeMultipartReq(t, "file", "img.png", "image/png", makePNG(t))
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200, got %d", resp.StatusCode)
	}
	for _, h := range []string{"X-NSFW-Score", "X-NSFW-Neutral", "X-NSFW-Porn", "X-NSFW-Hentai", "X-NSFW-Sexy", "X-NSFW-Drawings"} {
		if resp.Header.Get(h) != "" {
			t.Errorf("header %s should be absent when AddHeaders=false", h)
		}
	}
}

func TestMiddleware_customFormField(t *testing.T) {
	stub := &stubPredictor{scores: Scores{Porn: 0.9}}
	app := newApp(Config{Predictor: stub, AddHeaders: false, Threshold: 0.8, FormField: "image"})

	// send on the custom field — should be detected as NSFW
	req := makeMultipartReq(t, "image", "img.png", "image/png", makePNG(t))
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("want 403 on custom field, got %d", resp.StatusCode)
	}
}

func TestMiddleware_wrongFormField_passesThrough(t *testing.T) {
	stub := &stubPredictor{scores: Scores{Porn: 0.9}}
	app := newApp(Config{Predictor: stub, AddHeaders: false, Threshold: 0.8, FormField: "image"})

	// send on the default "file" field — middleware ignores it
	req := makeMultipartReq(t, "file", "img.png", "image/png", makePNG(t))
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 when field name doesn't match, got %d", resp.StatusCode)
	}
}

func TestMiddleware_nextSkip_bypassesDetection(t *testing.T) {
	stub := &stubPredictor{scores: Scores{Porn: 0.9}}
	app := newApp(Config{
		Predictor:  stub,
		AddHeaders: false,
		Threshold:  0.8,
		Next:       func(*fiber.Ctx) bool { return true },
	})

	req := makeMultipartReq(t, "file", "img.png", "image/png", makePNG(t))
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("want 200 when Next skips, got %d", resp.StatusCode)
	}
}

func TestMiddleware_predictorError_500(t *testing.T) {
	stub := &stubPredictor{err: errors.New("model exploded")}
	app := newApp(Config{Predictor: stub, AddHeaders: false, Threshold: 0.8})

	req := makeMultipartReq(t, "file", "img.png", "image/png", makePNG(t))
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("want 500 on predictor error, got %d", resp.StatusCode)
	}
}

func TestMiddleware_concurrent_noRace(t *testing.T) {
	stub := &stubPredictor{scores: Scores{Neutral: 0.99}}
	app := newApp(Config{Predictor: stub, AddHeaders: true, Threshold: 0.8})

	const n = 50
	errs := make([]error, n)
	codes := make([]int, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		i := i
		go func() {
			defer wg.Done()
			req := makeMultipartReq(t, "file", "img.png", "image/png", makePNG(t))
			resp, err := app.Test(req)
			errs[i] = err
			if err == nil {
				codes[i] = resp.StatusCode
			}
		}()
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("goroutine %d: %v", i, err)
		} else if codes[i] != http.StatusOK {
			t.Errorf("goroutine %d: want 200, got %d", i, codes[i])
		}
	}
}
