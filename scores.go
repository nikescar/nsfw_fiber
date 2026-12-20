package nsfwfiber

// Scores holds per-category probabilities from the NSFW model.
// Category order from gantman/nsfw_model: drawings, hentai, neutral, porn, sexy.
type Scores struct {
	Drawings float32
	Hentai   float32
	Neutral  float32
	Porn     float32
	Sexy     float32
}

// NSFWScore returns the combined explicit score (hentai + porn + sexy).
func (s Scores) NSFWScore() float32 {
	return s.Hentai + s.Porn + s.Sexy
}
