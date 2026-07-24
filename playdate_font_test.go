package main

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/golang/freetype"
)

func TestPlaydateExportUsesPerGlyphSelection(t *testing.T) {
	fontBytes, err := os.ReadFile("../../universcondensed_bold.ttf")
	if os.IsNotExist(err) {
		t.Skip("project fixture font is not available")
	}
	if err != nil {
		t.Fatal(err)
	}
	ttfFont, err := freetype.ParseFont(fontBytes)
	if err != nil {
		t.Fatal(err)
	}

	cfg := Config{
		AntialiasScale:        4,
		Letters:               "J",
		PlaydateCharSet:       " J",
		OpacityThreshold:      128,
		PerGlyphRange:         0.25,
		PerGlyphWeightPenalty: 1.0,
		PerGlyphBoundsPenalty: 0.15,
	}
	base := AnalysisResult{FontSize: 14.18}
	results := []AnalysisResult{base, {FontSize: 14.43}}
	metrics, err := measurePlaydateFont(ttfFont, base.FontSize, uniqueRunes(cfg.PlaydateCharSet))
	if err != nil {
		t.Fatal(err)
	}
	layout := newPlaydateFontLayout(metrics, cfg)
	renderer := func(char rune, fontSize float64, offset image.Point) *image.Gray {
		return renderPlaydateGlyphCell(ttfFont, char, fontSize, offset, layout)
	}
	optimizations, sizes, offsets := optimizeGlyphSizesWithRenderer(base, results, cfg, renderer)
	if len(optimizations) != 1 {
		t.Fatalf("optimized %d glyphs; want 1", len(optimizations))
	}
	if sizes['J'] != 14.43 || !optimizations[0].rasterChanged {
		t.Fatalf("J selection = %.2f, changed=%t; want 14.43 and changed", sizes['J'], optimizations[0].rasterChanged)
	}

	outputDir := t.TempDir()
	baselinePath := filepath.Join(outputDir, "baseline.png")
	optimizedPath := filepath.Join(outputDir, "optimized.png")
	if err := writePlaydateFontPNGWithOptions(ttfFont, base.FontSize, layout, nil, nil, nil, baselinePath); err != nil {
		t.Fatal(err)
	}
	if err := writePlaydateFontPNGWithOptions(ttfFont, base.FontSize, layout, sizes, offsets, nil, optimizedPath); err != nil {
		t.Fatal(err)
	}
	baseline, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatal(err)
	}
	optimized, err := os.ReadFile(optimizedPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(baseline, optimized) {
		t.Fatal("optimized Playdate PNG is byte-identical to the baseline")
	}
}
