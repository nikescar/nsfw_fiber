package nsfwfiber

import "testing"

func TestNSFWScore(t *testing.T) {
	tests := []struct {
		name   string
		s      Scores
		expect float32
	}{
		{"zero", Scores{}, 0},
		{"neutral_only", Scores{Neutral: 0.95}, 0},
		{"drawings_only", Scores{Drawings: 0.9}, 0},
		{"hentai_only", Scores{Hentai: 0.5}, 0.5},
		{"porn_only", Scores{Porn: 0.9}, 0.9},
		{"sexy_only", Scores{Sexy: 0.3}, 0.3},
		{"combined", Scores{Hentai: 0.3, Porn: 0.4, Sexy: 0.1}, 0.8},
		{"all_categories", Scores{Drawings: 0.1, Hentai: 0.2, Neutral: 0.1, Porn: 0.3, Sexy: 0.1}, 0.6},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.s.NSFWScore()
			if diff := got - tc.expect; diff < -1e-5 || diff > 1e-5 {
				t.Errorf("NSFWScore() = %v, want %v (diff %v)", got, tc.expect, diff)
			}
		})
	}
}
