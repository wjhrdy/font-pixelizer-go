package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"

	"github.com/golang/freetype"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/math/fixed"
)

var fontSheetLines = []string{
	" !\"#$%&'()*+,-./",
	"0123456789:;<=>?",
	"@ABCDEFGHIJKLMNO",
	"PQRSTUVWXYZ[\\]^_",
	"`abcdefghijklmno",
	"pqrstuvwxyz{|}~■",
}

type fontSheetLayout struct {
	scale              int
	highCellWidth      int
	highCellHeight     int
	highBaselineOffset int
	highSpacing        int
	highEdgeOffset     int
	highWidth          int
	highHeight         int
	targetWidth        int
	targetHeight       int
	columns            int
	rows               int
	positions          map[rune]image.Point
}

func newFontSheetLayout(ttfFont *truetype.Font, baseSize float64, cfg Config) fontSheetLayout {
	scale := cfg.AntialiasScale
	if scale < 1 {
		scale = 1
	}
	scaledSize := baseSize * float64(scale)
	face := truetype.NewFace(ttfFont, &truetype.Options{Size: scaledSize, DPI: 72})
	defer face.Close()

	maxWidth := 0
	positions := make(map[rune]image.Point)
	for row, line := range fontSheetLines {
		for column, char := range line {
			advance, _ := face.GlyphAdvance(char)
			maxWidth = max(maxWidth, int(float64(advance)/64.0))
			positions[char] = image.Pt(column, row)
		}
	}

	bounds := ttfFont.Bounds(fixed.Int26_6(scaledSize * 64))
	ascent := int(float64(bounds.Max.Y) / 64.0)
	descent := int(float64(-bounds.Min.Y) / 64.0)
	paddingTop := 8 * scale
	paddingBottom := 4 * scale
	highCellWidth := maxWidth + 8
	if cfg.MirrorPairs != "" {
		// Equal horizontal sampling phases make a mirrored source exact in its
		// partner cell after whole-sheet downsampling.
		highCellWidth = alignUp(highCellWidth, scale)
	}
	highCellHeight := paddingTop + ascent + descent + paddingBottom
	columns := 16
	rows := 6
	highSpacing := scale
	highEdgeOffset := scale
	highWidth := highEdgeOffset*2 + highCellWidth*columns + highSpacing*(columns-1)
	highHeight := highEdgeOffset*2 + highCellHeight*rows + highSpacing*(rows-1)

	return fontSheetLayout{
		scale:              scale,
		highCellWidth:      highCellWidth,
		highCellHeight:     highCellHeight,
		highBaselineOffset: paddingTop + ascent,
		highSpacing:        highSpacing,
		highEdgeOffset:     highEdgeOffset,
		highWidth:          highWidth,
		highHeight:         highHeight,
		targetWidth:        highWidth / scale,
		targetHeight:       highHeight / scale,
		columns:            columns,
		rows:               rows,
		positions:          positions,
	}
}

// renderGlyphCell renders a glyph in its real sheet slot, downsamples using the
// complete sheet geometry, and returns the resulting cropped raster. Its pixels
// therefore match the exported sheet rather than an isolated-glyph approximation.
func renderGlyphCell(ttfFont *truetype.Font, char rune, fontSize float64, layout fontSheetLayout) *image.Gray {
	return renderGlyphCellAtOffset(ttfFont, char, fontSize, image.Point{}, layout)
}

func renderGlyphCellAtOffset(ttfFont *truetype.Font, char rune, fontSize float64, offset image.Point, layout fontSheetLayout) *image.Gray {
	highResolution := newWhiteGray(image.Rect(0, 0, layout.highWidth, layout.highHeight))
	position, ok := layout.positions[char]
	if !ok {
		position = image.Point{}
	}
	drawGlyphInSheetCell(highResolution, ttfFont, char, fontSize, position, offset, layout)
	downsampled := downsampleImage(highResolution, layout.targetWidth, layout.targetHeight)
	return cropToContent(applyThreshold(downsampled, 127))
}

func generateExactFontSheet(ttfFont *truetype.Font, baseSize float64, glyphSizes map[rune]float64, mirrorSources map[rune]rune, outputPath string, cfg Config) error {
	layout := newFontSheetLayout(ttfFont, baseSize, cfg)
	return generateExactFontSheetWithLayout(ttfFont, baseSize, glyphSizes, nil, mirrorSources, outputPath, layout)
}

func generateExactFontSheetWithLayout(ttfFont *truetype.Font, baseSize float64, glyphSizes map[rune]float64, glyphOffsets map[rune]image.Point, mirrorSources map[rune]rune, outputPath string, layout fontSheetLayout) error {
	highResolution := newWhiteGray(image.Rect(0, 0, layout.highWidth, layout.highHeight))
	for row, line := range fontSheetLines {
		for column, char := range line {
			position := image.Pt(column, row)
			drawChar := char
			if source, ok := mirrorSources[char]; ok {
				drawChar = source
			}
			size := baseSize
			if selected, ok := glyphSizes[drawChar]; ok {
				size = selected
			}
			offset := glyphOffsets[drawChar]

			if _, mirror := mirrorSources[char]; mirror {
				drawMirroredGlyphInSheetCell(highResolution, ttfFont, drawChar, size, position, offset, layout)
			} else {
				drawGlyphInSheetCell(highResolution, ttfFont, drawChar, size, position, offset, layout)
			}
		}
	}

	downsampled := downsampleImage(highResolution, layout.targetWidth, layout.targetHeight)
	thresholded := applyThreshold(downsampled, 127)
	file, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	defer file.Close()
	if err := png.Encode(file, thresholded); err != nil {
		return fmt.Errorf("failed to encode PNG: %w", err)
	}
	return nil
}

func drawGlyphInSheetCell(dst *image.Gray, ttfFont *truetype.Font, char rune, fontSize float64, position, offset image.Point, layout fontSheetLayout) {
	scaledSize := fontSize * float64(layout.scale)
	face := truetype.NewFace(ttfFont, &truetype.Options{Size: scaledSize, DPI: 72})
	advance, _ := face.GlyphAdvance(char)
	charWidth := int(float64(advance) / 64.0)
	face.Close()

	cellX := layout.highEdgeOffset + position.X*(layout.highCellWidth+layout.highSpacing)
	cellY := layout.highEdgeOffset + position.Y*(layout.highCellHeight+layout.highSpacing)
	context := freetype.NewContext()
	context.SetDPI(72)
	context.SetFont(ttfFont)
	context.SetFontSize(scaledSize)
	context.SetClip(dst.Bounds())
	context.SetDst(dst)
	context.SetSrc(&image.Uniform{C: color.Black})
	context.DrawString(string(char), freetype.Pt(cellX+(layout.highCellWidth-charWidth)/2+offset.X, cellY+layout.highBaselineOffset+offset.Y))
}

func drawMirroredGlyphInSheetCell(dst *image.Gray, ttfFont *truetype.Font, char rune, fontSize float64, position, offset image.Point, layout fontSheetLayout) {
	cell := newWhiteGray(image.Rect(0, 0, layout.highCellWidth, layout.highCellHeight))
	scaledSize := fontSize * float64(layout.scale)
	face := truetype.NewFace(ttfFont, &truetype.Options{Size: scaledSize, DPI: 72})
	advance, _ := face.GlyphAdvance(char)
	charWidth := int(float64(advance) / 64.0)
	face.Close()

	context := freetype.NewContext()
	context.SetDPI(72)
	context.SetFont(ttfFont)
	context.SetFontSize(scaledSize)
	context.SetClip(cell.Bounds())
	context.SetDst(cell)
	context.SetSrc(&image.Uniform{C: color.Black})
	context.DrawString(string(char), freetype.Pt((layout.highCellWidth-charWidth)/2+offset.X, layout.highBaselineOffset+offset.Y))

	cellX := layout.highEdgeOffset + position.X*(layout.highCellWidth+layout.highSpacing)
	cellY := layout.highEdgeOffset + position.Y*(layout.highCellHeight+layout.highSpacing)
	for y := 0; y < layout.highCellHeight; y++ {
		for x := 0; x < layout.highCellWidth; x++ {
			dst.SetGray(cellX+x, cellY+y, cell.GrayAt(layout.highCellWidth-1-x, y))
		}
	}
}

func analyzeGlyphRaster(img *image.Gray) (float64, GlyphRasterMetrics) {
	cropped := cropToContent(img)
	return calculateSurfaceRatio(cropped), GlyphRasterMetrics{
		Area:   calculateArea(cropped),
		Width:  cropped.Bounds().Dx(),
		Height: cropped.Bounds().Dy(),
	}
}

func newWhiteGray(bounds image.Rectangle) *image.Gray {
	img := image.NewGray(bounds)
	draw.Draw(img, bounds, &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	return img
}

func alignUp(value, multiple int) int {
	return ((value + multiple - 1) / multiple) * multiple
}
