package main

import (
	"image"
	"image/color"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/golang/freetype"
)

func TestFinalSheetRasterRejectsWorseJCandidate(t *testing.T) {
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
		PerGlyphRange:         0.25,
		PerGlyphWeightPenalty: 1.0,
		PerGlyphBoundsPenalty: 0.15,
		MirrorPairs:           "(){}",
	}
	layout := newFontSheetLayout(ttfFont, 14.18, cfg)
	baseRatio, baseMetrics := analyzeGlyphRaster(renderGlyphCell(ttfFont, 'J', 14.18, layout))
	candidateRatio, candidateMetrics := analyzeGlyphRaster(renderGlyphCell(ttfFont, 'J', 13.97, layout))
	if candidateRatio <= baseRatio {
		t.Fatalf("13.97 J ratio = %.8f; want worse than 14.18 ratio %.8f", candidateRatio, baseRatio)
	}

	results := []AnalysisResult{
		{FontSize: 14.18, LetterSurfaceRatios: map[rune]float64{'J': baseRatio}, LetterRasterMetrics: map[rune]GlyphRasterMetrics{'J': baseMetrics}},
		{FontSize: 13.97, LetterSurfaceRatios: map[rune]float64{'J': candidateRatio}, LetterRasterMetrics: map[rune]GlyphRasterMetrics{'J': candidateMetrics}},
	}
	size, _, _ := chooseGlyphSize('J', 14.18, baseRatio, baseMetrics, results, cfg)
	if size != 14.18 {
		t.Fatalf("chooseGlyphSize() selected %.2f for J; want unchanged 14.18", size)
	}
}

func TestSymmetryShiftImprovesOnlyAlongMirrorAxis(t *testing.T) {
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
	layout := newFontSheetLayout(ttfFont, 14.18, Config{AntialiasScale: 4, MirrorPairs: "(){}"})
	base := renderGlyphCell(ttfFont, 'C', 14.18, layout)
	baseSymmetry := checkLetterSymmetry('C', cropToContent(base))
	offset, shifted, shiftedSymmetry := optimizeSymmetryGlyphShift(ttfFont, 'C', 14.18, base, baseSymmetry, 1, layout)
	if offset != (image.Point{Y: 1}) {
		t.Fatalf("C symmetry offset = %v; want vertical high-resolution shift (0,1)", offset)
	}
	if baseSymmetry.SymmetryError != 2 || shiftedSymmetry.SymmetryError != 0 {
		t.Fatalf("C symmetry error = %d → %d; want 2 → 0", baseSymmetry.SymmetryError, shiftedSymmetry.SymmetryError)
	}
	_, baseMetrics := analyzeGlyphRaster(base)
	_, shiftedMetrics := analyzeGlyphRaster(shifted)
	if shiftedMetrics.Height != baseMetrics.Height {
		t.Fatalf("C shift changed height from %d to %d", baseMetrics.Height, shiftedMetrics.Height)
	}
}

func TestSymmetryShiftCanChangeWidthWhilePreservingHeight(t *testing.T) {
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
	layout := newFontSheetLayout(ttfFont, 14.18, Config{AntialiasScale: 4, MirrorPairs: "(){}"})
	base := renderGlyphCell(ttfFont, 'A', 14.18, layout)
	baseSymmetry := checkLetterSymmetry('A', cropToContent(base))
	offset, shifted, shiftedSymmetry := optimizeSymmetryGlyphShift(ttfFont, 'A', 14.18, base, baseSymmetry, 2, layout)
	if offset.X == 0 || offset.Y != 0 {
		t.Fatalf("A symmetry offset = %v; want a nonzero horizontal-only shift", offset)
	}
	if shiftedSymmetry.SymmetryError >= baseSymmetry.SymmetryError {
		t.Fatalf("A symmetry error = %d → %d; want an improvement", baseSymmetry.SymmetryError, shiftedSymmetry.SymmetryError)
	}
	_, baseMetrics := analyzeGlyphRaster(base)
	_, shiftedMetrics := analyzeGlyphRaster(shifted)
	if shiftedMetrics.Height != baseMetrics.Height {
		t.Fatalf("A shift changed height from %d to %d", baseMetrics.Height, shiftedMetrics.Height)
	}
	if shiftedMetrics.Width == baseMetrics.Width {
		t.Fatalf("A shift kept width %d; fixture should prove width changes are allowed", baseMetrics.Width)
	}
}

func TestDualAxisGlyphSearchesShiftCombinations(t *testing.T) {
	vertical, horizontal := symmetryAxesForLetter('O')
	if !vertical || !horizontal {
		t.Fatalf("O axes = vertical %t, horizontal %t; want both", vertical, horizontal)
	}
	result := checkLetterSymmetry('O', image.NewGray(image.Rect(0, 0, 3, 3)))
	if result.Axis != "both" {
		t.Fatalf("O symmetry axis = %q; want both", result.Axis)
	}
	if !shiftOffsetLess(image.Pt(1, 0), image.Pt(1, 1)) {
		t.Fatal("shift tie-break should prefer the shorter combined shift")
	}
}

func TestSymmetryNeighborhoodFindsPerfectEWithoutShifting(t *testing.T) {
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
	layout := newFontSheetLayout(ttfFont, 14.18, Config{AntialiasScale: 4, MirrorPairs: "(){}"})
	base := renderGlyphCell(ttfFont, 'E', 14.18, layout)
	baseSymmetry := checkLetterSymmetry('E', cropToContent(base))
	results := []AnalysisResult{{FontSize: 14.05}, {FontSize: 14.18}}
	size, offset, optimized, symmetry := optimizeSymmetryGlyphNeighborhood(
		ttfFont, 'E', 14.18, base, baseSymmetry, results, 0.25, 2, layout,
	)
	if math.Abs(size-14.05) > 1e-12 {
		t.Fatalf("E size = %.2f; want nearest perfect size 14.05", size)
	}
	if offset != (image.Point{}) {
		t.Fatalf("E offset = %v; want no shift", offset)
	}
	if symmetry.SymmetryError != 0 {
		t.Fatalf("E symmetry error = %d; want perfect", symmetry.SymmetryError)
	}
	_, baseMetrics := analyzeGlyphRaster(base)
	_, optimizedMetrics := analyzeGlyphRaster(optimized)
	if optimizedMetrics.Height != baseMetrics.Height {
		t.Fatalf("E height changed from %d to %d", baseMetrics.Height, optimizedMetrics.Height)
	}
}

func TestOptionalSymmetrySetsCanOverlap(t *testing.T) {
	cfg := Config{
		Letters:                 "A",
		SymmetryVerticalExtra:   "vwx08",
		SymmetryHorizontalExtra: "cx038",
		SymmetryRotational:      "Zz",
	}
	addConfiguredSymmetryLetters(&cfg)
	for _, char := range "cvwx083Zz" {
		if !strings.ContainsRune(cfg.Letters, char) {
			t.Fatalf("configured symmetry character %q was not added to analysis letters %q", char, cfg.Letters)
		}
	}

	blank := image.NewGray(image.Rect(0, 0, 3, 3))
	result := checkLetterSymmetryForConfig('x', blank, cfg)
	if result.Axis != "both" || !result.Vertical || !result.Horizontal || result.Rotational {
		t.Fatalf("x symmetry result = %+v; want vertical and horizontal only", result)
	}
	result = checkLetterSymmetryForConfig('z', blank, cfg)
	if result.Axis != "rotational" || !result.Rotational {
		t.Fatalf("z symmetry result = %+v; want rotational", result)
	}
	result = checkLetterSymmetryForConfig('3', blank, cfg)
	if result.Axis != "horizontal" {
		t.Fatalf("3 symmetry axis = %q; want horizontal", result.Axis)
	}
}

func TestMeasureRotationalSymmetry(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 3, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			img.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	img.SetGray(0, 0, color.Gray{Y: 0})
	img.SetGray(2, 2, color.Gray{Y: 0})
	if error := measureRotationalSymmetry(img); error != 0 {
		t.Fatalf("rotational error = %d; want 0", error)
	}
	img.SetGray(2, 2, color.Gray{Y: 255})
	if error := measureRotationalSymmetry(img); error != 1 {
		t.Fatalf("rotational error = %d; want 1", error)
	}
}
