package main

import (
	"math"
	"testing"
)

func TestPerGlyphExtraDoesNotReplaceAnalysisLetters(t *testing.T) {
	chars := perGlyphCharacters(Config{Letters: "ABC", PerGlyphExtra: "bCA"})
	if got, want := string(chars), "ABCb"; got != want {
		t.Fatalf("perGlyphCharacters() = %q; want %q", got, want)
	}
}

func TestChooseGlyphSize(t *testing.T) {
	metrics := GlyphRasterMetrics{Area: 10, Width: 4, Height: 6}
	results := []AnalysisResult{
		{FontSize: 9.7, LetterSurfaceRatios: map[rune]float64{'R': 0.7}, LetterRasterMetrics: map[rune]GlyphRasterMetrics{'R': metrics}}, // Outside the window.
		{FontSize: 9.8, LetterSurfaceRatios: map[rune]float64{'R': 0.8}, LetterRasterMetrics: map[rune]GlyphRasterMetrics{'R': metrics}},
		{FontSize: 9.9, LetterSurfaceRatios: map[rune]float64{'R': 0.8}, LetterRasterMetrics: map[rune]GlyphRasterMetrics{'R': metrics}},  // Same score, closer.
		{FontSize: 10.1, LetterSurfaceRatios: map[rune]float64{'R': 0.8}, LetterRasterMetrics: map[rune]GlyphRasterMetrics{'R': metrics}}, // Same score/distance; lower size wins.
	}

	size, ratio, _ := chooseGlyphSize('R', 10.0, 1.0, metrics, results, Config{PerGlyphRange: 0.2})
	if size != 9.9 || ratio != 0.8 {
		t.Fatalf("chooseGlyphSize() = %.2f, %.2f; want 9.90, 0.80", size, ratio)
	}
}

func TestChooseGlyphSizePrefersBaseOnScoreTie(t *testing.T) {
	metrics := GlyphRasterMetrics{Area: 10, Width: 4, Height: 6}
	results := []AnalysisResult{
		{FontSize: 9.9, LetterSurfaceRatios: map[rune]float64{'N': 1.0}, LetterRasterMetrics: map[rune]GlyphRasterMetrics{'N': metrics}},
		{FontSize: 10.0, LetterSurfaceRatios: map[rune]float64{'N': 1.0}, LetterRasterMetrics: map[rune]GlyphRasterMetrics{'N': metrics}},
		{FontSize: 10.1, LetterSurfaceRatios: map[rune]float64{'N': 1.0}, LetterRasterMetrics: map[rune]GlyphRasterMetrics{'N': metrics}},
	}

	size, _, _ := chooseGlyphSize('N', 10.0, 1.0, metrics, results, Config{PerGlyphRange: 0.2})
	if size != 10.0 {
		t.Fatalf("chooseGlyphSize() size = %.2f; want unchanged base size 10.00", size)
	}
}

func TestGlyphCandidateObjectivePenalizesWeightAndBoundsDrift(t *testing.T) {
	base := GlyphRasterMetrics{Area: 20, Width: 5, Height: 8}
	candidate := GlyphRasterMetrics{Area: 24, Width: 5, Height: 9}
	cfg := Config{PerGlyphWeightPenalty: 0.5, PerGlyphBoundsPenalty: 0.15}

	got := glyphCandidateObjective(1.0, base, candidate, cfg)
	want := 1.25 // 1.0 + (20% * 0.5) + (1px * 0.15)
	if math.Abs(got-want) > 1e-12 {
		t.Fatalf("glyphCandidateObjective() = %.4f; want %.4f", got, want)
	}
}
