//go:build !noort

package nsfwfiber

import (
	"fmt"
	"image"
	"os"
	"runtime"
	"sync"

	"github.com/nfnt/resize"
	ort "github.com/yalue/onnxruntime_go"
)

// Detector wraps an ONNX session for thread-safe NSFW image classification.
type Detector struct {
	mu      sync.Mutex
	session *ort.AdvancedSession
	input   *ort.Tensor[float32]
	output  *ort.Tensor[float32]
}

// ponytail: ortInitErr is process-global because ORT's C runtime is too.
// ORT_LIB_PATH must be correct before the first NewDetector call; changing it after has no effect.
var (
	ortOnce    sync.Once
	ortInitErr error
)

// NewDetector loads the ONNX model at modelPath and returns a ready Detector.
// The ORT shared library is located via ORT_LIB_PATH env var or a platform default.
func NewDetector(modelPath string) (*Detector, error) {
	ortOnce.Do(func() {
		ort.SetSharedLibraryPath(ortLibPath())
		ortInitErr = ort.InitializeEnvironment()
	})
	if ortInitErr != nil {
		return nil, fmt.Errorf("init ort env: %w", ortInitErr)
	}

	inputs, outputs, err := ort.GetInputOutputInfo(modelPath)
	if err != nil {
		return nil, fmt.Errorf("get model info: %w", err)
	}
	if len(inputs) == 0 || len(outputs) == 0 {
		return nil, fmt.Errorf("model has no inputs or outputs")
	}

	// Input: NHWC [1, 299, 299, 3] — gantman model expects 299×299 RGB, /255.0
	inputTensor, err := ort.NewEmptyTensor[float32](ort.NewShape(1, 299, 299, 3))
	if err != nil {
		return nil, fmt.Errorf("create input tensor: %w", err)
	}

	// Output: [1, 5]
	outputTensor, err := ort.NewEmptyTensor[float32](ort.NewShape(1, 5))
	if err != nil {
		inputTensor.Destroy()
		return nil, fmt.Errorf("create output tensor: %w", err)
	}

	opts, err := ort.NewSessionOptions()
	if err != nil {
		inputTensor.Destroy()
		outputTensor.Destroy()
		return nil, fmt.Errorf("create session options: %w", err)
	}
	defer opts.Destroy()

	session, err := ort.NewAdvancedSession(modelPath,
		[]string{inputs[0].Name}, []string{outputs[0].Name},
		[]ort.ArbitraryTensor{inputTensor},
		[]ort.ArbitraryTensor{outputTensor},
		opts)
	if err != nil {
		inputTensor.Destroy()
		outputTensor.Destroy()
		return nil, fmt.Errorf("create ort session: %w", err)
	}

	return &Detector{session: session, input: inputTensor, output: outputTensor}, nil
}

// Predict classifies img and returns per-category scores.
func (d *Detector) Predict(img image.Image) (Scores, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.session == nil {
		return Scores{}, fmt.Errorf("detector is closed")
	}

	resized := resize.Resize(299, 299, img, resize.Bilinear)
	data := d.input.GetData()

	i := 0
	for y := 0; y < 299; y++ {
		for x := 0; x < 299; x++ {
			r, g, b, _ := resized.At(x, y).RGBA()
			data[i*3] = float32(r>>8) / 255.0
			data[i*3+1] = float32(g>>8) / 255.0
			data[i*3+2] = float32(b>>8) / 255.0
			i++
		}
	}

	if err := d.session.Run(); err != nil {
		return Scores{}, fmt.Errorf("run session: %w", err)
	}

	out := d.output.GetData()
	return Scores{
		Drawings: out[0],
		Hentai:   out[1],
		Neutral:  out[2],
		Porn:     out[3],
		Sexy:     out[4],
	}, nil
}

// Close releases ONNX session and tensor memory. Safe to call multiple times.
func (d *Detector) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.session == nil {
		return
	}
	d.session.Destroy()
	d.input.Destroy()
	d.output.Destroy()
	d.session = nil
	d.input = nil
	d.output = nil
}

func ortLibPath() string {
	if p := os.Getenv("ORT_LIB_PATH"); p != "" {
		return p
	}
	switch runtime.GOOS {
	case "windows":
		return "onnxruntime.dll"
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return "onnxruntime_arm64.dylib"
		}
		return "onnxruntime_amd64.dylib"
	default: // linux
		if runtime.GOARCH == "arm64" {
			return "onnxruntime_arm64.so"
		}
		return "onnxruntime.so"
	}
}
