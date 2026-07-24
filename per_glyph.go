package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

type glyphOptimization struct {
	char                  rune
	baseSize              float64
	chosenSize            float64
	baseRatio             float64
	chosenRatio           float64
	baseObjective         float64
	chosenObjective       float64
	offset                image.Point
	symmetryAxis          string
	baseSymmetryError     int
	chosenSymmetryError   int
	baseVerticalError     int
	chosenVerticalError   int
	baseHorizontalError   int
	chosenHorizontalError int
	baseRotationalError   int
	chosenRotationalError int
	improvement           float64
	areaDrift             float64
	boundsDrift           int
	locked                bool
	rasterChanged         bool
	baseWidth             int
	baseHeight            int
	optimizedWidth        int
	optimizedHeight       int
}

type glyphCellRenderer func(char rune, fontSize float64, offset image.Point) *image.Gray

func generatePerGlyphProof(ttfFont *truetype.Font, results []AnalysisResult, cfg Config) error {
	if len(results) == 0 {
		return fmt.Errorf("no analyzed font sizes available")
	}

	base := results[0]
	layout := newFontSheetLayout(ttfFont, base.FontSize, cfg)
	optimizations, sizes, offsets := optimizeGlyphSizes(ttfFont, base, results, cfg, layout)
	mirrorSelections, mirrorSources, pairOffsets := chooseMirrorSources(ttfFont, optimizations, sizes, cfg, layout)
	for char, offset := range pairOffsets {
		offsets[char] = offset
	}
	outputDir := "per_glyph"
	if cfg.OutputDir != "" {
		outputDir = filepath.Join(cfg.OutputDir, "per_glyph")
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("create per-glyph output directory: %w", err)
	}
	if len(mirrorSelections) > 0 {
		if err := writeMirrorPairReport(filepath.Join(outputDir, "mirror_pair_report.tsv"), mirrorSelections); err != nil {
			return err
		}
	}

	reportPath := filepath.Join(outputDir, "per_glyph_report.tsv")
	if err := writePerGlyphReport(reportPath, base.FontSize, cfg, optimizations); err != nil {
		return err
	}

	baselinePath := filepath.Join(outputDir, "baseline.png")
	optimizedPath := filepath.Join(outputDir, "optimized.png")
	if err := generateExactFontSheetWithLayout(ttfFont, base.FontSize, nil, nil, nil, baselinePath, layout); err != nil {
		return fmt.Errorf("generate baseline sheet: %w", err)
	}
	if err := generateExactFontSheetWithLayout(ttfFont, base.FontSize, sizes, offsets, mirrorSources, optimizedPath, layout); err != nil {
		return fmt.Errorf("generate optimized sheet: %w", err)
	}

	comparisonPath := filepath.Join(outputDir, "comparison.png")
	if err := writeSheetComparison(baselinePath, optimizedPath, comparisonPath); err != nil {
		return fmt.Errorf("generate comparison preview: %w", err)
	}

	adjusted := 0
	totalBaseRatio := 0.0
	totalChosenRatio := 0.0
	for _, item := range optimizations {
		totalBaseRatio += item.baseRatio
		totalChosenRatio += item.chosenRatio
		if item.rasterChanged {
			adjusted++
		}
	}
	meanImprovement := 0.0
	if totalBaseRatio > 0 {
		meanImprovement = (totalBaseRatio - totalChosenRatio) / totalBaseRatio * 100
	}

	fmt.Println("\n" + strings.Repeat("=", 80))
	fmt.Println("PER-GLYPH LOCAL SIZE SEARCH (PROOF OF CONCEPT)")
	fmt.Println(strings.Repeat("=", 80))
	fmt.Printf("Base size: %.2f; search window: ±%.2f; candidates from %.3f size sweep rerendered in final cells\n",
		base.FontSize, cfg.PerGlyphRange, cfg.SizeStep)
	if cfg.PerGlyphExtra != "" {
		fmt.Printf("Additional per-glyph-only characters: %s\n", cfg.PerGlyphExtra)
	}
	fmt.Printf("Penalties: ink-area drift × %.2f; bounds drift × %.2f per pixel\n",
		cfg.PerGlyphWeightPenalty, cfg.PerGlyphBoundsPenalty)
	if cfg.SymmetryShift > 0 {
		fmt.Printf("Symmetry shift: ±%d high-resolution pixel(s) along each symmetry-relevant axis; raster height fixed\n", cfg.SymmetryShift)
	}
	fmt.Printf("Locally changed rasters: %d/%d; aggregate perimeter/area improvement: %.2f%%\n",
		adjusted, len(optimizations), meanImprovement)
	fmt.Printf("%-5s %-9s %-9s %-12s %-12s %-9s\n", "Glyph", "Base", "Chosen", "Base ratio", "New ratio", "Improve")
	shown := append([]glyphOptimization(nil), optimizations...)
	sort.SliceStable(shown, func(i, j int) bool { return shown[i].improvement > shown[j].improvement })
	for _, item := range shown {
		if !item.rasterChanged {
			continue
		}
		fmt.Printf("%-5c %-9.2f %-9.2f %-12.5f %-12.5f %8.2f%%\n",
			item.char, item.baseSize, item.chosenSize,
			item.baseRatio, item.chosenRatio, item.improvement)
	}
	if cfg.SymmetryShift > 0 {
		fmt.Println("Symmetry shifts:")
		for _, item := range optimizations {
			if item.offset == (image.Point{}) {
				continue
			}
			fmt.Printf("  %c (%s): shift (%+d,%+d) high-resolution pixel(s), error %d → %d\n",
				item.char, item.symmetryAxis, item.offset.X, item.offset.Y,
				item.baseSymmetryError, item.chosenSymmetryError)
		}
	}
	printMirrorPairSummary(mirrorSelections)
	fmt.Printf("Results: %s\n", outputDir)

	return nil
}

func optimizeGlyphSizes(ttfFont *truetype.Font, base AnalysisResult, results []AnalysisResult, cfg Config, layout fontSheetLayout) ([]glyphOptimization, map[rune]float64, map[rune]image.Point) {
	renderer := func(char rune, fontSize float64, offset image.Point) *image.Gray {
		return renderGlyphCellAtOffset(ttfFont, char, fontSize, offset, layout)
	}
	return optimizeGlyphSizesWithRenderer(base, results, cfg, renderer)
}

func optimizeGlyphSizesWithRenderer(base AnalysisResult, results []AnalysisResult, cfg Config, renderer glyphCellRenderer) ([]glyphOptimization, map[rune]float64, map[rune]image.Point) {
	chars := perGlyphCharacters(cfg)
	items := make([]glyphOptimization, 0, len(chars))
	sizes := make(map[rune]float64, len(chars))
	offsets := make(map[rune]image.Point, len(chars))

	for _, char := range chars {
		baseImage := renderer(char, base.FontSize, image.Point{})
		baseRatio, baseMetrics := analyzeGlyphRaster(baseImage)
		bestSize := base.FontSize
		bestRatio := baseRatio
		bestMetrics := baseMetrics
		baseSymmetry := checkLetterSymmetryForConfig(char, cropToContent(baseImage), cfg)
		locked := !cfg.PerGlyphAll && baseSymmetry.Axis != "none"

		if !locked {
			fixedCellResults := make([]AnalysisResult, 0)
			for _, candidate := range results {
				if math.Abs(candidate.FontSize-base.FontSize) > cfg.PerGlyphRange+1e-12 {
					continue
				}
				candidateImage := renderer(char, candidate.FontSize, image.Point{})
				ratio, metrics := analyzeGlyphRaster(candidateImage)
				fixedCellResults = append(fixedCellResults, AnalysisResult{
					FontSize:            candidate.FontSize,
					LetterSurfaceRatios: map[rune]float64{char: ratio},
					LetterRasterMetrics: map[rune]GlyphRasterMetrics{char: metrics},
				})
			}
			bestSize, bestRatio, bestMetrics = chooseGlyphSize(char, base.FontSize, baseRatio, baseMetrics, fixedCellResults, cfg)
		}

		bestOffset := image.Point{}
		optimizedImage := renderer(char, bestSize, image.Point{})
		chosenSymmetry := checkLetterSymmetryForConfig(char, cropToContent(optimizedImage), cfg)
		if baseSymmetry.Axis != "none" && locked && (cfg.PerGlyphRange > 0 || cfg.SymmetryShift > 0) {
			bestSize, bestOffset, optimizedImage, chosenSymmetry = optimizeSymmetryGlyphNeighborhoodWithRenderer(
				char, base.FontSize, baseImage, baseSymmetry,
				results, cfg.PerGlyphRange, cfg.SymmetryShift, renderer,
			)
			bestRatio, bestMetrics = analyzeGlyphRaster(optimizedImage)
		} else if baseSymmetry.Axis != "none" && cfg.SymmetryShift > 0 {
			bestOffset, optimizedImage, chosenSymmetry = optimizeSymmetryGlyphShiftWithRenderer(
				char, bestSize, optimizedImage, chosenSymmetry, cfg.SymmetryShift, renderer,
			)
			bestRatio, bestMetrics = analyzeGlyphRaster(optimizedImage)
		}
		improvement := 0.0
		if baseRatio > 0 {
			improvement = (baseRatio - bestRatio) / baseRatio * 100
		}
		areaDrift := proportionalAreaDrift(baseMetrics, bestMetrics)
		boundsDrift := glyphBoundsDrift(baseMetrics, bestMetrics)
		items = append(items, glyphOptimization{
			char:                  char,
			baseSize:              base.FontSize,
			chosenSize:            bestSize,
			baseRatio:             baseRatio,
			chosenRatio:           bestRatio,
			baseObjective:         baseRatio,
			chosenObjective:       glyphCandidateObjective(bestRatio, baseMetrics, bestMetrics, cfg),
			offset:                bestOffset,
			symmetryAxis:          baseSymmetry.Axis,
			baseSymmetryError:     baseSymmetry.SymmetryError,
			chosenSymmetryError:   chosenSymmetry.SymmetryError,
			baseVerticalError:     baseSymmetry.VerticalError,
			chosenVerticalError:   chosenSymmetry.VerticalError,
			baseHorizontalError:   baseSymmetry.HorizontalError,
			chosenHorizontalError: chosenSymmetry.HorizontalError,
			baseRotationalError:   baseSymmetry.RotationalError,
			chosenRotationalError: chosenSymmetry.RotationalError,
			improvement:           improvement,
			areaDrift:             areaDrift,
			boundsDrift:           boundsDrift,
			locked:                locked,
			rasterChanged:         !grayImagesEqual(baseImage, optimizedImage),
			baseWidth:             baseImage.Bounds().Dx(),
			baseHeight:            baseImage.Bounds().Dy(),
			optimizedWidth:        optimizedImage.Bounds().Dx(),
			optimizedHeight:       optimizedImage.Bounds().Dy(),
		})
		sizes[char] = bestSize
		offsets[char] = bestOffset
	}

	return items, sizes, offsets
}

func perGlyphCharacters(cfg Config) []rune {
	return uniqueRunes(cfg.Letters + cfg.PerGlyphExtra)
}

func optimizeSymmetryGlyphShift(ttfFont *truetype.Font, char rune, fontSize float64, unshifted *image.Gray, unshiftedSymmetry SymmetryResult, radius int, layout fontSheetLayout) (image.Point, *image.Gray, SymmetryResult) {
	renderer := func(char rune, fontSize float64, offset image.Point) *image.Gray {
		return renderGlyphCellAtOffset(ttfFont, char, fontSize, offset, layout)
	}
	return optimizeSymmetryGlyphShiftWithRenderer(char, fontSize, unshifted, unshiftedSymmetry, radius, renderer)
}

func optimizeSymmetryGlyphShiftWithRenderer(char rune, fontSize float64, unshifted *image.Gray, unshiftedSymmetry SymmetryResult, radius int, renderer glyphCellRenderer) (image.Point, *image.Gray, SymmetryResult) {
	_, offset, optimized, symmetry := optimizeSymmetryGlyphNeighborhoodWithRenderer(
		char, fontSize, unshifted, unshiftedSymmetry,
		nil, 0, radius, renderer,
	)
	return offset, optimized, symmetry
}

func optimizeSymmetryGlyphNeighborhood(ttfFont *truetype.Font, char rune, baseSize float64, unshifted *image.Gray, unshiftedSymmetry SymmetryResult, results []AnalysisResult, sizeRange float64, shiftRadius int, layout fontSheetLayout) (float64, image.Point, *image.Gray, SymmetryResult) {
	renderer := func(char rune, fontSize float64, offset image.Point) *image.Gray {
		return renderGlyphCellAtOffset(ttfFont, char, fontSize, offset, layout)
	}
	return optimizeSymmetryGlyphNeighborhoodWithRenderer(char, baseSize, unshifted, unshiftedSymmetry, results, sizeRange, shiftRadius, renderer)
}

func optimizeSymmetryGlyphNeighborhoodWithRenderer(char rune, baseSize float64, unshifted *image.Gray, unshiftedSymmetry SymmetryResult, results []AnalysisResult, sizeRange float64, shiftRadius int, renderer glyphCellRenderer) (float64, image.Point, *image.Gray, SymmetryResult) {
	_, baseMetrics := analyzeGlyphRaster(unshifted)
	bestSize := baseSize
	bestOffset := image.Point{}
	bestImage := unshifted
	bestSymmetry := unshiftedSymmetry
	candidateSizes := []float64{baseSize}
	for _, result := range results {
		if math.Abs(result.FontSize-baseSize) <= sizeRange+1e-12 && math.Abs(result.FontSize-baseSize) > 1e-12 {
			candidateSizes = append(candidateSizes, result.FontSize)
		}
	}

	xMin, xMax := 0, 0
	yMin, yMax := 0, 0
	if unshiftedSymmetry.Vertical || unshiftedSymmetry.Rotational {
		xMin, xMax = -shiftRadius, shiftRadius
	}
	if unshiftedSymmetry.Horizontal || unshiftedSymmetry.Rotational {
		yMin, yMax = -shiftRadius, shiftRadius
	}
	for _, candidateSize := range candidateSizes {
		for shiftY := yMin; shiftY <= yMax; shiftY++ {
			for shiftX := xMin; shiftX <= xMax; shiftX++ {
				offset := image.Pt(shiftX, shiftY)
				candidate := renderer(char, candidateSize, offset)
				_, metrics := analyzeGlyphRaster(candidate)
				if metrics.Height != baseMetrics.Height {
					continue
				}
				symmetry := measureRequestedSymmetry(char, cropToContent(candidate), SymmetryRequirements{
					Vertical: unshiftedSymmetry.Vertical, Horizontal: unshiftedSymmetry.Horizontal, Rotational: unshiftedSymmetry.Rotational,
				})
				if symmetryCandidateLess(symmetry, candidateSize, offset, bestSymmetry, bestSize, bestOffset, baseSize) {
					bestSize, bestOffset, bestImage, bestSymmetry = candidateSize, offset, candidate, symmetry
				}
			}
		}
	}
	return bestSize, bestOffset, bestImage, bestSymmetry
}

func symmetryCandidateLess(candidateSymmetry SymmetryResult, candidateSize float64, candidateOffset image.Point, currentSymmetry SymmetryResult, currentSize float64, currentOffset image.Point, baseSize float64) bool {
	if candidateSymmetry.SymmetryError != currentSymmetry.SymmetryError {
		return candidateSymmetry.SymmetryError < currentSymmetry.SymmetryError
	}
	candidateSizeDistance := math.Abs(candidateSize - baseSize)
	currentSizeDistance := math.Abs(currentSize - baseSize)
	if math.Abs(candidateSizeDistance-currentSizeDistance) > 1e-12 {
		return candidateSizeDistance < currentSizeDistance
	}
	if candidateOffset != currentOffset {
		return shiftOffsetLess(candidateOffset, currentOffset)
	}
	return candidateSize < currentSize
}

func shiftOffsetLess(candidate, current image.Point) bool {
	candidateDistance := absInt(candidate.X) + absInt(candidate.Y)
	currentDistance := absInt(current.X) + absInt(current.Y)
	if candidateDistance != currentDistance {
		return candidateDistance < currentDistance
	}
	if absInt(candidate.X) != absInt(current.X) {
		return absInt(candidate.X) < absInt(current.X)
	}
	if candidate.X != current.X {
		return candidate.X < current.X
	}
	return candidate.Y < current.Y
}

func chooseGlyphSize(char rune, baseSize, baseRatio float64, baseMetrics GlyphRasterMetrics, results []AnalysisResult, cfg Config) (float64, float64, GlyphRasterMetrics) {
	bestSize := baseSize
	bestRatio := baseRatio
	bestMetrics := baseMetrics
	bestObjective := glyphCandidateObjective(baseRatio, baseMetrics, baseMetrics, cfg)
	const epsilon = 1e-12
	for _, candidate := range results {
		if math.Abs(candidate.FontSize-baseSize) > cfg.PerGlyphRange+epsilon {
			continue
		}
		ratio, ok := candidate.LetterSurfaceRatios[char]
		if !ok {
			continue
		}
		metrics, ok := candidate.LetterRasterMetrics[char]
		if !ok {
			continue
		}
		objective := glyphCandidateObjective(ratio, baseMetrics, metrics, cfg)
		candidateDistance := math.Abs(candidate.FontSize - baseSize)
		bestDistance := math.Abs(bestSize - baseSize)
		betterObjective := objective < bestObjective-epsilon
		closerTie := math.Abs(objective-bestObjective) <= epsilon && candidateDistance < bestDistance-epsilon
		lowerTie := math.Abs(objective-bestObjective) <= epsilon && math.Abs(candidateDistance-bestDistance) <= epsilon && candidate.FontSize < bestSize
		if betterObjective || closerTie || lowerTie {
			bestRatio = ratio
			bestSize = candidate.FontSize
			bestMetrics = metrics
			bestObjective = objective
		}
	}
	return bestSize, bestRatio, bestMetrics
}

func glyphCandidateObjective(ratio float64, base, candidate GlyphRasterMetrics, cfg Config) float64 {
	return ratio + cfg.PerGlyphWeightPenalty*proportionalAreaDrift(base, candidate) +
		cfg.PerGlyphBoundsPenalty*float64(glyphBoundsDrift(base, candidate))
}

func proportionalAreaDrift(base, candidate GlyphRasterMetrics) float64 {
	if base.Area == 0 {
		return 0
	}
	return math.Abs(float64(candidate.Area-base.Area)) / float64(base.Area)
}

func glyphBoundsDrift(base, candidate GlyphRasterMetrics) int {
	return absInt(candidate.Width-base.Width) + absInt(candidate.Height-base.Height)
}

func writePerGlyphReport(path string, baseSize float64, cfg Config, items []glyphOptimization) error {
	var report strings.Builder
	fmt.Fprintf(&report, "# base_size\t%.4f\n", baseSize)
	fmt.Fprintf(&report, "# search_range\t%.4f\n", cfg.PerGlyphRange)
	fmt.Fprintf(&report, "# candidate_step\t%.4f\n", cfg.SizeStep)
	fmt.Fprintf(&report, "# symmetry_shift_high_res_pixels\t%d\n", cfg.SymmetryShift)
	fmt.Fprintf(&report, "# symmetry_vertical_extra\t%s\n", cfg.SymmetryVerticalExtra)
	fmt.Fprintf(&report, "# symmetry_horizontal_extra\t%s\n", cfg.SymmetryHorizontalExtra)
	fmt.Fprintf(&report, "# symmetry_rotational\t%s\n", cfg.SymmetryRotational)
	report.WriteString("glyph\tbase_size\tchosen_size\tsymmetry_axis\tsymmetry_shift_x_high_res\tsymmetry_shift_y_high_res\tbase_symmetry_error\tchosen_symmetry_error\tbase_vertical_error\tchosen_vertical_error\tbase_horizontal_error\tchosen_horizontal_error\tbase_rotational_error\tchosen_rotational_error\tbase_perimeter_area\tchosen_perimeter_area\tchosen_objective\timprovement_percent\tarea_drift_percent\tbounds_drift_pixels\tlocked_from_compactness_search\traster_changed\tbase_bounds\tchosen_bounds\n")
	for _, item := range items {
		fmt.Fprintf(&report, "%c\t%.4f\t%.4f\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%.8f\t%.8f\t%.8f\t%.4f\t%.4f\t%d\t%t\t%t\t%dx%d\t%dx%d\n",
			item.char, item.baseSize, item.chosenSize, item.symmetryAxis,
			item.offset.X, item.offset.Y, item.baseSymmetryError, item.chosenSymmetryError,
			item.baseVerticalError, item.chosenVerticalError,
			item.baseHorizontalError, item.chosenHorizontalError,
			item.baseRotationalError, item.chosenRotationalError,
			item.baseRatio, item.chosenRatio,
			item.chosenObjective, item.improvement, item.areaDrift*100, item.boundsDrift,
			item.locked, item.rasterChanged, item.baseWidth, item.baseHeight,
			item.optimizedWidth, item.optimizedHeight)
	}
	if err := os.WriteFile(path, []byte(report.String()), 0644); err != nil {
		return fmt.Errorf("write per-glyph report: %w", err)
	}
	return nil
}

func grayImagesEqual(left, right *image.Gray) bool {
	if left.Bounds().Dx() != right.Bounds().Dx() || left.Bounds().Dy() != right.Bounds().Dy() {
		return false
	}
	for y := 0; y < left.Bounds().Dy(); y++ {
		for x := 0; x < left.Bounds().Dx(); x++ {
			if left.GrayAt(x, y) != right.GrayAt(x, y) {
				return false
			}
		}
	}
	return true
}

func writeSheetComparison(baselinePath, optimizedPath, outputPath string) error {
	baseline, err := decodePNG(baselinePath)
	if err != nil {
		return err
	}
	optimized, err := decodePNG(optimizedPath)
	if err != nil {
		return err
	}

	const scale = 4
	const margin = 18
	const labelHeight = 24
	panelWidth := baseline.Bounds().Dx() * scale
	panelHeight := baseline.Bounds().Dy() * scale
	canvas := image.NewNRGBA(image.Rect(0, 0, margin*3+panelWidth*2, margin*2+labelHeight+panelHeight))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.NRGBA{R: 245, G: 245, B: 242, A: 255}}, image.Point{}, draw.Src)

	drawLabel(canvas, margin, margin+13, "BASELINE (one global size)")
	drawLabel(canvas, margin*2+panelWidth, margin+13, "PER-GLYPH LOCAL SEARCH")
	drawNearest(canvas, image.Pt(margin, margin+labelHeight), baseline, scale)
	drawNearest(canvas, image.Pt(margin*2+panelWidth, margin+labelHeight), optimized, scale)

	file, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, canvas)
}

func decodePNG(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return png.Decode(file)
}

func drawNearest(dst draw.Image, origin image.Point, src image.Image, scale int) {
	bounds := src.Bounds()
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			pixel := src.At(bounds.Min.X+x, bounds.Min.Y+y)
			cell := image.Rect(origin.X+x*scale, origin.Y+y*scale, origin.X+(x+1)*scale, origin.Y+(y+1)*scale)
			draw.Draw(dst, cell, &image.Uniform{C: pixel}, image.Point{}, draw.Src)
		}
	}
}

func drawLabel(dst draw.Image, x, y int, label string) {
	drawer := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(color.NRGBA{R: 30, G: 30, B: 30, A: 255}),
		Face: basicfont.Face7x13,
		Dot:  fixed.P(x, y),
	}
	drawer.DrawString(label)
}
