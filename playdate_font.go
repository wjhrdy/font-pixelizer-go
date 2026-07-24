package main

// Playdate font metrics and image-table layout are adapted from pdfontconv by
// Thomas ten Cate (MIT): https://github.com/ttencate/pdfontconv

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/golang/freetype"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/math/fixed"
)

type playdateGlyphMetric struct {
	char    rune
	advance int
	left    int
	right   int
	ascent  int
	descent int
	width   int
}

type playdateFontMetrics struct {
	glyphs     []playdateGlyphMetric
	offsetX    int
	tracking   int
	cellWidth  int
	cellHeight int
	ascent     int
}

type playdateFontLayout struct {
	metrics       playdateFontMetrics
	positions     map[rune]int
	columns       int
	rows          int
	scale         int
	highWidth     int
	highHeight    int
	targetWidth   int
	targetHeight  int
	grayThreshold uint8
}

func generatePlaydateFonts(ttfFont *truetype.Font, results []AnalysisResult, cfg Config) error {
	if cfg.OpacityThreshold < 0 || cfg.OpacityThreshold > 255 {
		return fmt.Errorf("threshold must be between 0 and 255")
	}
	if len(results) == 0 {
		return fmt.Errorf("no analyzed sizes available")
	}

	outputDir := cfg.OutputDir
	if outputDir == "" {
		outputDir = "."
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	baseName := cfg.PlaydateBaseName
	if baseName == "" {
		inputName := filepath.Base(cfg.FontPath)
		baseName = strings.TrimSuffix(inputName, filepath.Ext(inputName))
	}
	baseName = safeFontBaseName(baseName)

	chars := uniqueRunes(cfg.PlaydateCharSet)
	if len(chars) == 0 {
		return fmt.Errorf("charset must contain at least one character")
	}

	count := min(cfg.TopN, len(results))
	fmt.Println("\n" + strings.Repeat("=", 80))
	fmt.Printf("GENERATING %d PLAYDATE FONT(S)\n", count)
	fmt.Println(strings.Repeat("=", 80))

	for i := 0; i < count; i++ {
		result := results[i]
		resultBaseName := baseName
		if count > 1 {
			sizeSuffix := strings.ReplaceAll(fmt.Sprintf("%.2f", result.FontSize), ".", "_")
			resultBaseName = fmt.Sprintf("%s-%spx", baseName, sizeSuffix)
		}

		metrics, err := measurePlaydateFont(ttfFont, result.FontSize, chars)
		if err != nil {
			return fmt.Errorf("measure %.2fpx font: %w", result.FontSize, err)
		}

		layout := newPlaydateFontLayout(metrics, cfg)
		var glyphSizes map[rune]float64
		var glyphOffsets map[rune]image.Point
		var mirrorSources map[rune]rune
		if playdatePerGlyphEnabled(cfg) {
			renderer := func(char rune, fontSize float64, offset image.Point) *image.Gray {
				return renderPlaydateGlyphCell(ttfFont, char, fontSize, offset, layout)
			}
			optimizations, sizes, offsets := optimizeGlyphSizesWithRenderer(result, results, cfg, renderer)
			mirrorSelections, mirrors, pairOffsets := chooseMirrorSourcesWithRenderer(optimizations, sizes, cfg, renderer)
			for char, offset := range pairOffsets {
				offsets[char] = offset
			}
			glyphSizes, glyphOffsets, mirrorSources = sizes, offsets, mirrors
			if err := writePerGlyphReport(filepath.Join(outputDir, resultBaseName+"-playdate-per-glyph.tsv"), result.FontSize, cfg, optimizations); err != nil {
				return err
			}
			if len(mirrorSelections) > 0 {
				if err := writeMirrorPairReport(filepath.Join(outputDir, resultBaseName+"-playdate-mirror-pairs.tsv"), mirrorSelections); err != nil {
					return err
				}
			}
			changed := 0
			for _, item := range optimizations {
				if item.rasterChanged {
					changed++
				}
			}
			fmt.Printf("Playdate per-glyph optimization changed %d/%d analyzed rasters\n", changed, len(optimizations))
			printMirrorPairSummary(mirrorSelections)
		}

		pngName := fmt.Sprintf("%s-table-%d-%d.png", resultBaseName, metrics.cellWidth, metrics.cellHeight)
		pngPath := filepath.Join(outputDir, pngName)
		if err := writePlaydateFontPNGWithOptions(ttfFont, result.FontSize, layout, glyphSizes, glyphOffsets, mirrorSources, pngPath); err != nil {
			return err
		}

		fntPath := filepath.Join(outputDir, resultBaseName+".fnt")
		if err := writePlaydateFNT(ttfFont, result.FontSize, metrics, fntPath); err != nil {
			return err
		}

		fmt.Printf("%.2fpx (symmetry %.0f%%): %s + %s\n",
			result.FontSize, result.SymmetryScore, filepath.Base(fntPath), pngName)
	}

	return nil
}

func playdatePerGlyphEnabled(cfg Config) bool {
	return cfg.PerGlyphRange > 0 || cfg.SymmetryShift > 0 || cfg.MirrorPairs != ""
}

func measurePlaydateFont(ttfFont *truetype.Font, fontSize float64, chars []rune) (playdateFontMetrics, error) {
	face := truetype.NewFace(ttfFont, &truetype.Options{Size: fontSize, DPI: 72})
	defer face.Close()

	metrics := playdateFontMetrics{glyphs: make([]playdateGlyphMetric, 0, len(chars))}
	maxAdvance := 0
	maxLeft := 0
	maxRight := 0
	maxAscent := 0
	maxDescent := 0

	for _, char := range chars {
		bounds, advance, ok := face.GlyphBounds(char)
		if !ok && char != ' ' {
			return playdateFontMetrics{}, fmt.Errorf("font does not contain %s", fntGlyphName(char))
		}

		glyph := playdateGlyphMetric{
			char:    char,
			advance: roundFixed(advance),
			left:    ceilFixed(-bounds.Min.X),
			right:   ceilFixed(bounds.Max.X),
			ascent:  ceilFixed(-bounds.Min.Y),
			descent: ceilFixed(bounds.Max.Y),
		}
		metrics.glyphs = append(metrics.glyphs, glyph)
		maxAdvance = max(maxAdvance, glyph.advance)
		maxLeft = max(maxLeft, glyph.left)
		maxRight = max(maxRight, glyph.right)
		maxAscent = max(maxAscent, glyph.ascent)
		maxDescent = max(maxDescent, glyph.descent)
	}

	metrics.offsetX = max(maxLeft, 0)
	metrics.tracking = -metrics.offsetX
	overflow := 0
	for _, glyph := range metrics.glyphs {
		overflow = max(overflow, metrics.offsetX+glyph.right-glyph.advance+metrics.tracking)
	}
	metrics.tracking -= overflow
	for i := range metrics.glyphs {
		metrics.glyphs[i].width = metrics.glyphs[i].advance - metrics.tracking
	}

	metrics.cellWidth = max(maxAdvance+maxLeft, maxLeft+maxRight)
	metrics.cellHeight = maxAscent + maxDescent
	metrics.ascent = maxAscent
	if metrics.cellWidth <= 0 || metrics.cellHeight <= 0 {
		return playdateFontMetrics{}, fmt.Errorf("invalid cell size %dx%d", metrics.cellWidth, metrics.cellHeight)
	}

	return metrics, nil
}

func writePlaydateFontPNG(ttfFont *truetype.Font, fontSize float64, metrics playdateFontMetrics, cfg Config, outputPath string) error {
	layout := newPlaydateFontLayout(metrics, cfg)
	return writePlaydateFontPNGWithOptions(ttfFont, fontSize, layout, nil, nil, nil, outputPath)
}

func newPlaydateFontLayout(metrics playdateFontMetrics, cfg Config) playdateFontLayout {
	columns := int(math.Ceil(math.Sqrt(float64(len(metrics.glyphs)))))
	rows := int(math.Ceil(float64(len(metrics.glyphs)) / float64(columns)))
	scale := cfg.AntialiasScale
	if scale < 1 {
		scale = 1
	}
	positions := make(map[rune]int, len(metrics.glyphs))
	for index, glyph := range metrics.glyphs {
		positions[glyph.char] = index
	}
	targetWidth := columns * metrics.cellWidth
	targetHeight := rows * metrics.cellHeight
	return playdateFontLayout{
		metrics: metrics, positions: positions, columns: columns, rows: rows, scale: scale,
		highWidth: targetWidth * scale, highHeight: targetHeight * scale,
		targetWidth: targetWidth, targetHeight: targetHeight,
		grayThreshold: uint8(255 - cfg.OpacityThreshold),
	}
}

func writePlaydateFontPNGWithOptions(ttfFont *truetype.Font, fontSize float64, layout playdateFontLayout, glyphSizes map[rune]float64, glyphOffsets map[rune]image.Point, mirrorSources map[rune]rune, outputPath string) error {
	highResolution := image.NewGray(image.Rect(0, 0, layout.highWidth, layout.highHeight))
	draw.Draw(highResolution, highResolution.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)

	for index, glyph := range layout.metrics.glyphs {
		drawChar := glyph.char
		if source, ok := mirrorSources[glyph.char]; ok {
			drawChar = source
		}
		size := fontSize
		if selected, ok := glyphSizes[drawChar]; ok {
			size = selected
		}
		offset := glyphOffsets[drawChar]
		if _, mirror := mirrorSources[glyph.char]; mirror {
			drawMirroredPlaydateGlyphInCell(highResolution, ttfFont, drawChar, size, index, offset, layout)
		} else if err := drawPlaydateGlyphInCell(highResolution, ttfFont, drawChar, size, index, offset, layout); err != nil {
			return err
		}
	}

	downsampled := downsampleImage(highResolution, layout.targetWidth, layout.targetHeight)
	thresholded := applyThreshold(downsampled, layout.grayThreshold)
	output := image.NewNRGBA(thresholded.Bounds())
	for y := thresholded.Bounds().Min.Y; y < thresholded.Bounds().Max.Y; y++ {
		for x := thresholded.Bounds().Min.X; x < thresholded.Bounds().Max.X; x++ {
			if thresholded.GrayAt(x, y).Y == 0 {
				output.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			}
		}
	}

	file, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", outputPath, err)
	}
	defer file.Close()
	if err := png.Encode(file, output); err != nil {
		return fmt.Errorf("encode %s: %w", outputPath, err)
	}
	return nil
}

func renderPlaydateGlyphCell(ttfFont *truetype.Font, char rune, fontSize float64, offset image.Point, layout playdateFontLayout) *image.Gray {
	if _, ok := layout.positions[char]; !ok {
		return image.NewGray(image.Rect(0, 0, 1, 1))
	}
	// Playdate cells are exact integer multiples of the antialiasing scale,
	// so rendering one local cell has the same sampling phase as its slot in
	// the complete image table while avoiding a full-sheet allocation per
	// optimization candidate.
	highWidth := layout.metrics.cellWidth * layout.scale
	highHeight := layout.metrics.cellHeight * layout.scale
	highResolution := newWhiteGray(image.Rect(0, 0, highWidth, highHeight))
	if err := drawPlaydateGlyphInCell(highResolution, ttfFont, char, fontSize, 0, offset, layout); err != nil {
		return image.NewGray(image.Rect(0, 0, 1, 1))
	}
	downsampled := downsampleImage(highResolution, layout.metrics.cellWidth, layout.metrics.cellHeight)
	return cropToContent(applyThreshold(downsampled, layout.grayThreshold))
}

func drawPlaydateGlyphInCell(dst *image.Gray, ttfFont *truetype.Font, char rune, fontSize float64, index int, offset image.Point, layout playdateFontLayout) error {
	column := index % layout.columns
	row := index / layout.columns
	x := (column*layout.metrics.cellWidth+layout.metrics.offsetX)*layout.scale + offset.X
	y := (row*layout.metrics.cellHeight+layout.metrics.ascent)*layout.scale + offset.Y
	context := freetype.NewContext()
	context.SetDPI(72)
	context.SetFont(ttfFont)
	context.SetFontSize(fontSize * float64(layout.scale))
	context.SetClip(dst.Bounds())
	context.SetDst(dst)
	context.SetSrc(&image.Uniform{C: color.Black})
	if _, err := context.DrawString(string(char), freetype.Pt(x, y)); err != nil {
		return fmt.Errorf("render %s: %w", fntGlyphName(char), err)
	}
	return nil
}

func drawMirroredPlaydateGlyphInCell(dst *image.Gray, ttfFont *truetype.Font, char rune, fontSize float64, index int, offset image.Point, layout playdateFontLayout) {
	cellWidth := layout.metrics.cellWidth * layout.scale
	cellHeight := layout.metrics.cellHeight * layout.scale
	cell := newWhiteGray(image.Rect(0, 0, cellWidth, cellHeight))
	context := freetype.NewContext()
	context.SetDPI(72)
	context.SetFont(ttfFont)
	context.SetFontSize(fontSize * float64(layout.scale))
	context.SetClip(cell.Bounds())
	context.SetDst(cell)
	context.SetSrc(&image.Uniform{C: color.Black})
	x := layout.metrics.offsetX*layout.scale + offset.X
	y := layout.metrics.ascent*layout.scale + offset.Y
	context.DrawString(string(char), freetype.Pt(x, y))

	column := index % layout.columns
	row := index / layout.columns
	cellX := column * cellWidth
	cellY := row * cellHeight
	for y := 0; y < cellHeight; y++ {
		for x := 0; x < cellWidth; x++ {
			dst.SetGray(cellX+x, cellY+y, cell.GrayAt(cellWidth-1-x, y))
		}
	}
}

func writePlaydateFNT(ttfFont *truetype.Font, fontSize float64, metrics playdateFontMetrics, outputPath string) error {
	face := truetype.NewFace(ttfFont, &truetype.Options{Size: fontSize, DPI: 72})
	defer face.Close()

	var output strings.Builder
	output.WriteString("-- Generated by font-pixelizer-go; Playdate export derived from pdfontconv\n")
	fmt.Fprintf(&output, "tracking=%d\n", metrics.tracking)
	for _, glyph := range metrics.glyphs {
		fmt.Fprintf(&output, "%s %d\n", fntGlyphName(glyph.char), glyph.width)
	}
	for _, left := range metrics.glyphs {
		for _, right := range metrics.glyphs {
			if !isPrintableASCII(left.char) || !isPrintableASCII(right.char) {
				continue
			}
			kern := roundFixed(face.Kern(left.char, right.char))
			if kern != 0 {
				fmt.Fprintf(&output, "%c%c %d\n", left.char, right.char, kern)
			}
		}
	}

	if err := os.WriteFile(outputPath, []byte(output.String()), 0644); err != nil {
		return fmt.Errorf("write %s: %w", outputPath, err)
	}
	return nil
}

func uniqueRunes(value string) []rune {
	seen := make(map[rune]bool)
	result := make([]rune, 0, len(value))
	for _, char := range value {
		if unicode.IsControl(char) || seen[char] {
			continue
		}
		seen[char] = true
		result = append(result, char)
	}
	return result
}

func fntGlyphName(char rune) string {
	if char == ' ' {
		return "space"
	}
	if isPrintableASCII(char) {
		return string(char)
	}
	return fmt.Sprintf("U+%04X", char)
}

func isPrintableASCII(char rune) bool {
	return char >= 33 && char <= 126
}

func safeFontBaseName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, " ", "-")
	value = strings.ReplaceAll(value, ".", "_")
	return value
}

func roundFixed(value fixed.Int26_6) int {
	return int(math.Round(float64(value) / 64.0))
}

func ceilFixed(value fixed.Int26_6) int {
	return int(math.Ceil(float64(value) / 64.0))
}
