package nsfwfiber

import "image"

// Predictor classifies an image. *Detector implements this interface.
// Inject a custom implementation via Config.Predictor to avoid the ONNX runtime
// (useful in tests and custom inference backends).
type Predictor interface {
	Predict(image.Image) (Scores, error)
}
