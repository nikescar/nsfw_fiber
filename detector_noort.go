//go:build noort

package nsfwfiber

import (
	"fmt"
	"image"
	"sync"
)

// Detector is a no-op placeholder used when compiled without the ORT runtime.
// Real inference requires building without the noort tag.
type Detector struct {
	mu     sync.Mutex
	closed bool
}

// NewDetector always returns an error in noort builds.
func NewDetector(_ string) (*Detector, error) {
	return nil, fmt.Errorf("ORT runtime not available (built with -tags noort)")
}

func (d *Detector) Predict(_ image.Image) (Scores, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return Scores{}, fmt.Errorf("detector is closed")
	}
	return Scores{}, fmt.Errorf("ORT runtime not available (built with -tags noort)")
}

func (d *Detector) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
}

func ortLibPath() string { return "" }
