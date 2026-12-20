# nsfw-fiber

GoFiber middleware for NSFW image detection using [gantman/nsfw_model](https://github.com/GantMan/nsfw_model) converted to ONNX.

The ONNX model (~25 MB) is downloaded automatically from [iola1999/nsfw-detect-onnx](https://github.com/iola1999/nsfw-detect-onnx/releases/download/v1.0.0/model.onnx) on the first request if it isn't present locally.

## Prerequisites

The middleware requires the [ONNX Runtime](https://github.com/microsoft/onnxruntime/releases) shared library at runtime.

| Platform | Library file |
|---|---|
| Linux x64 | `onnxruntime.so` |
| Linux ARM64 | `onnxruntime_arm64.so` |
| macOS x64 | `onnxruntime_amd64.dylib` |
| macOS ARM64 | `onnxruntime_arm64.dylib` |
| Windows x64 | `onnxruntime.dll` |

Place the library in your working directory, or set the `ORT_LIB_PATH` environment variable to its full path.

The reference copies in `reference/onnxruntime_go_examples/third_party/` can be used directly for development.

## Installation

```bash
go get github.com/nikescar/nsfw-fiber
```

## Usage

```go
package main

import (
    "github.com/gofiber/fiber/v2"
    nsfwfiber "github.com/nikescar/nsfw-fiber"
)

func main() {
    app := fiber.New()

    // Attach middleware to upload endpoint (uses defaults)
    app.Post("/upload", nsfwfiber.New(), func(c *fiber.Ctx) error {
        return c.SendString("image accepted")
    })

    app.Listen(":3000")
}
```

### Custom configuration

```go
app.Post("/upload", nsfwfiber.New(nsfwfiber.Config{
    ModelPath:  "/var/data/nsfw_model.onnx", // local path; downloaded if absent
    ModelURL:   "https://...",               // override download source
    Threshold:  0.7,                         // block when hentai+porn+sexy >= 0.7
    FormField:  "image",                     // multipart field name
    AddHeaders: true,                        // add X-NSFW-* response headers
    Next: func(c *fiber.Ctx) bool {
        return c.Get("X-Admin") == "true" // skip for admins
    },
}), handler)
```

## Behaviour

1. Reads the image from the multipart field (default: `"file"`).
2. Resizes it to 299×299 and runs the NSFW classifier.
3. If the combined score (`hentai + porn + sexy`) ≥ `Threshold`, returns **HTTP 403**.
4. Otherwise calls `c.Next()` with optional score headers.

### Response headers (when `AddHeaders: true`)

| Header | Value |
|---|---|
| `X-NSFW-Score` | combined explicit score |
| `X-NSFW-Drawings` | drawings probability |
| `X-NSFW-Neutral` | neutral probability |
| `X-NSFW-Hentai` | hentai probability |
| `X-NSFW-Porn` | porn probability |
| `X-NSFW-Sexy` | sexy probability |

## Using the Detector directly

```go
det, err := nsfwfiber.NewDetector("model.onnx")
if err != nil {
    log.Fatal(err)
}
defer det.Close()

f, _ := os.Open("image.jpg")
img, _, _ := image.Decode(f)

scores, err := det.Predict(img)
fmt.Printf("NSFW score: %.2f\n", scores.NSFWScore())
```

## ORT_LIB_PATH example

```bash
export ORT_LIB_PATH=/usr/local/lib/onnxruntime.so
go run .
```
