package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/ioutil"
	"log"
	"math"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/golang/freetype"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/math/fixed"
)

// SymmetryResult holds symmetry metrics for a letter
type SymmetryResult struct {
	Letter          rune
	IsSymmetrical   bool
	SymmetryError   int // Total mismatched pixel pairs across requested symmetries
	Axis            string
	Vertical        bool
	Horizontal      bool
	Rotational      bool
	VerticalError   int
	HorizontalError int
	RotationalError int
}

type SymmetryRequirements struct {
	Vertical   bool
	Horizontal bool
	Rotational bool
}

const (
	defaultVerticalSymmetryLetters   = "OWMYHAXVTI"
	defaultHorizontalSymmetryLetters = "DECHIOX"
)

type GlyphRasterMetrics struct {
	Area   int
	Width  int
	Height int
}

// AnalysisResult holds the quality metrics for a specific font size
type AnalysisResult struct {
	FontSize            float64
	TotalAnomalies      int
	AvgAnomalies        float64
	LetterScores        map[rune]int
	LetterSurfaceRatios map[rune]float64 // Perimeter/area for each glyph; lower is better
	LetterRasterMetrics map[rune]GlyphRasterMetrics
	QualityScore        float64 // Lower is better
	SymmetryResults     []SymmetryResult
	SymmetricalCount    int     // Number of perfectly symmetrical letters
	SymmetryScore       float64 // Higher is better (percentage of symmetrical letters)
	SmoothnessScore     float64 // Higher is better (average area/perimeter ratio)
}

// Config holds the analysis configuration
type Config struct {
	FontPath                string
	MinSize                 float64
	MaxSize                 float64
	SizeStep                float64
	AntialiasScale          int
	Letters                 string
	OutputDir               string
	Verbose                 bool
	TopN                    int
	GenerateSheets          bool
	GeneratePlaydate        bool
	PlaydateBaseName        string
	PlaydateCharSet         string
	OpacityThreshold        int
	PerGlyphRange           float64
	PerGlyphExtra           string
	PerGlyphAll             bool
	PerGlyphWeightPenalty   float64
	PerGlyphBoundsPenalty   float64
	SymmetryShift           int
	SymmetryVerticalExtra   string
	SymmetryHorizontalExtra string
	SymmetryRotational      string
	MirrorPairs             string
	MirrorShift             int
}

func main() {
	cfg := Config{}

	flag.StringVar(&cfg.FontPath, "font", "", "Path to TrueType font file (required)")
	flag.Float64Var(&cfg.MinSize, "min", 8.0, "Minimum font size to test")
	flag.Float64Var(&cfg.MaxSize, "max", 64.0, "Maximum font size to test")
	flag.Float64Var(&cfg.SizeStep, "step", 0.01, "Font size increment step")
	flag.IntVar(&cfg.AntialiasScale, "scale", 4, "Antialiasing scale factor")
	flag.StringVar(&cfg.Letters, "letters", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "Letters to analyze")
	flag.StringVar(&cfg.OutputDir, "output", "", "Optional directory to save sample images")
	flag.BoolVar(&cfg.Verbose, "verbose", false, "Print detailed progress")
	flag.IntVar(&cfg.TopN, "topn", 10, "Number of top results to save as font sheets")
	flag.BoolVar(&cfg.GenerateSheets, "sheets", false, "Generate font sheets for top N sizes")
	flag.BoolVar(&cfg.GeneratePlaydate, "playdate", false, "Generate Playdate .fnt and image-table PNG files for the top N sizes")
	flag.StringVar(&cfg.PlaydateBaseName, "basename", "", "Base name for generated Playdate font files (defaults to the input font name)")
	flag.StringVar(&cfg.PlaydateCharSet, "charset", " !\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~", "Characters to include in generated Playdate fonts")
	flag.IntVar(&cfg.OpacityThreshold, "threshold", 128, "Opacity threshold used for generated Playdate glyphs (0-255)")
	flag.Float64Var(&cfg.PerGlyphRange, "per-glyph-range", 0, "Search this far above and below the winning size for a better size per glyph (0 keeps base sizes)")
	flag.StringVar(&cfg.PerGlyphExtra, "per-glyph-extra", "", "Additional glyphs to include only in the per-glyph search, without changing global size ranking")
	flag.BoolVar(&cfg.PerGlyphAll, "per-glyph-all", false, "Allow per-glyph optimization to alter symmetry-critical letters too")
	flag.Float64Var(&cfg.PerGlyphWeightPenalty, "per-glyph-weight-penalty", 1.0, "Penalty for proportional ink-area drift during per-glyph search")
	flag.Float64Var(&cfg.PerGlyphBoundsPenalty, "per-glyph-bounds-penalty", 0.15, "Penalty for each pixel of glyph bounds drift during per-glyph search")
	flag.IntVar(&cfg.SymmetryShift, "symmetry-shift", 0, "High-resolution pixel shift to try along each symmetry-relevant axis")
	flag.StringVar(&cfg.SymmetryVerticalExtra, "symmetry-vertical-extra", "", "Additional glyphs expected to have vertical mirror symmetry")
	flag.StringVar(&cfg.SymmetryHorizontalExtra, "symmetry-horizontal-extra", "", "Additional glyphs expected to have horizontal mirror symmetry")
	flag.StringVar(&cfg.SymmetryRotational, "symmetry-rotational", "", "Glyphs expected to have 180-degree rotational symmetry")
	flag.StringVar(&cfg.MirrorPairs, "mirror-pairs", "", "Pairs whose cleaner member should be mirrored into its partner, for example '(){}'")
	flag.IntVar(&cfg.MirrorShift, "mirror-shift", 1, "Horizontal high-resolution pixel shift to try when aligning mirror pairs")

	flag.Parse()

	if cfg.FontPath == "" {
		log.Fatal("Font path is required. Use -font flag.")
	}
	if cfg.SizeStep <= 0 {
		log.Fatal("Step must be greater than zero.")
	}
	if cfg.MinSize > cfg.MaxSize {
		log.Fatal("Minimum font size cannot be greater than maximum font size.")
	}
	if cfg.PerGlyphRange < 0 {
		log.Fatal("Per-glyph range cannot be negative.")
	}
	if cfg.PerGlyphWeightPenalty < 0 || cfg.PerGlyphBoundsPenalty < 0 {
		log.Fatal("Per-glyph penalties cannot be negative.")
	}
	if cfg.MirrorShift < 0 {
		log.Fatal("Mirror shift cannot be negative.")
	}
	if cfg.SymmetryShift < 0 {
		log.Fatal("Symmetry shift cannot be negative.")
	}
	pairs, err := parseMirrorPairs(cfg.MirrorPairs)
	if err != nil {
		log.Fatal(err)
	}
	for _, pair := range pairs {
		if !strings.ContainsRune(cfg.Letters, pair.left) {
			cfg.Letters += string(pair.left)
		}
		if !strings.ContainsRune(cfg.Letters, pair.right) {
			cfg.Letters += string(pair.right)
		}
	}
	addConfiguredSymmetryLetters(&cfg)

	if cfg.OutputDir != "" {
		if err := os.MkdirAll(cfg.OutputDir, 0755); err != nil {
			log.Fatalf("Failed to create output directory: %v", err)
		}
	}

	// Load font
	fontBytes, err := ioutil.ReadFile(cfg.FontPath)
	if err != nil {
		log.Fatalf("Failed to read font file: %v", err)
	}

	ttfFont, err := freetype.ParseFont(fontBytes)
	if err != nil {
		log.Fatalf("Failed to parse font: %v", err)
	}

	fmt.Printf("Analyzing font: %s\n", cfg.FontPath)
	fmt.Printf("Size range: %.2f - %.2f (step: %.2f)\n", cfg.MinSize, cfg.MaxSize, cfg.SizeStep)
	fmt.Printf("Letters: %s\n", cfg.Letters)
	if cfg.SymmetryVerticalExtra != "" || cfg.SymmetryHorizontalExtra != "" || cfg.SymmetryRotational != "" {
		fmt.Printf("Optional symmetry sets: vertical=%q horizontal=%q rotational=%q\n",
			cfg.SymmetryVerticalExtra, cfg.SymmetryHorizontalExtra, cfg.SymmetryRotational)
	}
	fmt.Printf("Total sizes to test: %d\n\n", int((cfg.MaxSize-cfg.MinSize)/cfg.SizeStep)+1)

	// Analyze all font sizes
	results := analyzeFontSizes(ttfFont, cfg)

	// Sort by symmetry score first (higher is better), then by smoothness (higher is better)
	sort.Slice(results, func(i, j int) bool {
		// First priority: symmetry score (higher is better)
		if results[i].SymmetryScore != results[j].SymmetryScore {
			return results[i].SymmetryScore > results[j].SymmetryScore
		}
		// Second priority: smoothness score (higher is better)
		return results[i].SmoothnessScore > results[j].SmoothnessScore
	})

	// Print top 20 results with symmetry information
	fmt.Println("\n" + strings.Repeat("=", 80))
	fmt.Println("TOP 20 FONT SIZES (sorted by symmetry, then smoothness)")
	fmt.Println(strings.Repeat("=", 80))
	fmt.Printf("%-8s %-12s %-12s %-12s %-15s\n",
		"Rank", "Font Size", "Symmetry%", "Sym Count", "Smoothness")
	fmt.Println(strings.Repeat("-", 80))

	for i := 0; i < 20 && i < len(results); i++ {
		r := results[i]
		fmt.Printf("%-8d %-12.2f %-12.1f %-12d %-15.4f\n",
			i+1, r.FontSize, r.SymmetryScore, r.SymmetricalCount,
			r.SmoothnessScore)
	}

	// Print summary statistics
	fmt.Println("\n" + strings.Repeat("=", 80))
	fmt.Println("RECOMMENDED FONT SIZES FOR CLEAN PIXELIZATION")
	fmt.Println(strings.Repeat("=", 80))

	// Find sizes with perfect symmetry (100%)
	perfectSymmetry := []AnalysisResult{}
	for _, r := range results {
		if r.SymmetryScore == 100.0 {
			perfectSymmetry = append(perfectSymmetry, r)
		}
	}

	if len(perfectSymmetry) > 0 {
		fmt.Printf("\nSizes with PERFECT symmetry (%d found):\n", len(perfectSymmetry))
		count := min(20, len(perfectSymmetry))
		for i := 0; i < count; i++ {
			fmt.Printf("  %.2f", perfectSymmetry[i].FontSize)
			if i < count-1 {
				fmt.Print(", ")
			}
		}
		if len(perfectSymmetry) > 20 {
			fmt.Printf(" ... and %d more", len(perfectSymmetry)-20)
		}
		fmt.Println()
	}

	fmt.Println("\nBest 10 sizes overall:")
	for i := 0; i < 10 && i < len(results); i++ {
		fmt.Printf("  %.2f (sym: %.0f%%)", results[i].FontSize, results[i].SymmetryScore)
		if i < 9 && i < len(results)-1 {
			fmt.Print(", ")
		}
	}
	fmt.Println()

	// Save detailed report if output directory specified
	if cfg.OutputDir != "" {
		saveDetailedReport(results, cfg)
	}

	// Generate font sheets for top N sizes if requested
	if cfg.GenerateSheets {
		generateFontSheets(ttfFont, results, cfg)
	}

	if cfg.GeneratePlaydate {
		if err := generatePlaydateFonts(ttfFont, results, cfg); err != nil {
			log.Fatalf("Failed to generate Playdate fonts: %v", err)
		}
	}

	if cfg.PerGlyphRange > 0 || cfg.SymmetryShift > 0 || cfg.MirrorPairs != "" {
		if err := generatePerGlyphProof(ttfFont, results, cfg); err != nil {
			log.Fatalf("Failed to generate per-glyph proof: %v", err)
		}
	}
}

func analyzeFontSizes(ttfFont *truetype.Font, cfg Config) []AnalysisResult {
	results := []AnalysisResult{}
	mu := sync.Mutex{}

	// Calculate number of sizes to test
	numSizes := int((cfg.MaxSize-cfg.MinSize)/cfg.SizeStep) + 1

	// Use worker pool for parallel processing
	numWorkers := 8
	sizeChan := make(chan float64, numWorkers*2)
	wg := sync.WaitGroup{}

	// Start workers
	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for size := range sizeChan {
				result := analyzeFontSize(ttfFont, size, cfg)

				mu.Lock()
				results = append(results, result)
				if cfg.Verbose && len(results)%100 == 0 {
					fmt.Printf("Progress: %d/%d sizes analyzed\n", len(results), numSizes)
				}
				mu.Unlock()
			}
		}()
	}

	// Send sizes to workers
	for size := cfg.MinSize; size <= cfg.MaxSize; size += cfg.SizeStep {
		sizeChan <- size
	}
	close(sizeChan)

	// Wait for all workers to finish
	wg.Wait()

	return results
}

func analyzeFontSize(ttfFont *truetype.Font, fontSize float64, cfg Config) AnalysisResult {
	result := AnalysisResult{
		FontSize:            fontSize,
		LetterScores:        make(map[rune]int),
		LetterSurfaceRatios: make(map[rune]float64),
		LetterRasterMetrics: make(map[rune]GlyphRasterMetrics),
		SymmetryResults:     make([]SymmetryResult, 0),
	}

	totalAnomalies := 0
	symmetricalCount := 0
	totalSymmetryLetters := 0
	totalSmoothness := 0.0

	for _, letter := range cfg.Letters {
		img := renderLetter(ttfFont, letter, fontSize, cfg.AntialiasScale)
		surfaceRatio := calculateSurfaceRatio(img)
		anomalies := int(surfaceRatio * 1000.0)

		result.LetterScores[letter] = anomalies
		result.LetterSurfaceRatios[letter] = surfaceRatio
		result.LetterRasterMetrics[letter] = GlyphRasterMetrics{
			Area: calculateArea(img), Width: img.Bounds().Dx(), Height: img.Bounds().Dy(),
		}
		totalAnomalies += anomalies

		// Calculate smoothness (area/perimeter ratio) for this letter
		smoothness := calculateSmoothness(img)
		totalSmoothness += smoothness

		// Check symmetry for this letter
		symResult := checkLetterSymmetryForConfig(letter, img, cfg)
		result.SymmetryResults = append(result.SymmetryResults, symResult)

		// Count symmetrical letters (only for letters that should be symmetrical)
		if symResult.Axis != "none" {
			totalSymmetryLetters++
			if symResult.IsSymmetrical {
				symmetricalCount++
			}
		}
	}

	result.TotalAnomalies = totalAnomalies
	result.AvgAnomalies = float64(totalAnomalies) / float64(len(cfg.Letters))
	result.QualityScore = result.AvgAnomalies
	result.SymmetricalCount = symmetricalCount
	result.SmoothnessScore = totalSmoothness / float64(len(cfg.Letters))

	// Calculate symmetry score (percentage of symmetrical letters)
	if totalSymmetryLetters > 0 {
		result.SymmetryScore = float64(symmetricalCount) / float64(totalSymmetryLetters) * 100.0
	} else {
		result.SymmetryScore = 100.0 // No symmetry letters to check
	}

	return result
}

func renderLetter(ttfFont *truetype.Font, letter rune, fontSize float64, antialiasScale int) *image.Gray {
	scaledSize := fontSize * float64(antialiasScale)

	// Create context for measuring
	c := freetype.NewContext()
	c.SetDPI(72)
	c.SetFont(ttfFont)
	c.SetFontSize(scaledSize)

	// Get font metrics
	bounds := ttfFont.Bounds(fixed.Int26_6(scaledSize * 64))
	ascent := int(float64(bounds.Max.Y) / 64.0)
	descent := int(float64(-bounds.Min.Y) / 64.0)
	height := ascent + descent

	// Measure letter width
	face := truetype.NewFace(ttfFont, &truetype.Options{
		Size: scaledSize,
		DPI:  72,
	})
	defer face.Close()

	advance, _ := face.GlyphAdvance(letter)
	width := int(float64(advance) / 64.0)

	// Add padding
	padding := int(scaledSize / 4)
	imgWidth := width + padding*2
	imgHeight := height + padding*2

	// Create high-resolution image
	img := image.NewGray(image.Rect(0, 0, imgWidth, imgHeight))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)

	// Setup freetype context for drawing
	c.SetClip(img.Bounds())
	c.SetDst(img)
	c.SetSrc(&image.Uniform{color.Black})

	// Draw letter
	pt := freetype.Pt(padding, padding+ascent)
	c.DrawString(string(letter), pt)

	// Downsample
	targetWidth := imgWidth / antialiasScale
	targetHeight := imgHeight / antialiasScale
	downsampled := downsampleImage(img, targetWidth, targetHeight)

	// Apply simple threshold (no dithering)
	thresholded := applyThreshold(downsampled, 127)

	// Crop to content
	cropped := cropToContent(thresholded)

	return cropped
}

func downsampleImage(src *image.Gray, targetWidth, targetHeight int) *image.Gray {
	dst := image.NewGray(image.Rect(0, 0, targetWidth, targetHeight))

	scaleX := float64(src.Bounds().Dx()) / float64(targetWidth)
	scaleY := float64(src.Bounds().Dy()) / float64(targetHeight)

	for y := 0; y < targetHeight; y++ {
		for x := 0; x < targetWidth; x++ {
			// Sample area in source image
			srcX := float64(x) * scaleX
			srcY := float64(y) * scaleY

			// Simple box filter - average pixels in the source region
			x0 := int(srcX)
			y0 := int(srcY)
			x1 := int(math.Min(srcX+scaleX, float64(src.Bounds().Max.X)))
			y1 := int(math.Min(srcY+scaleY, float64(src.Bounds().Max.Y)))

			sum := 0
			count := 0
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					sum += int(src.GrayAt(sx, sy).Y)
					count++
				}
			}

			if count > 0 {
				avg := uint8(sum / count)
				dst.SetGray(x, y, color.Gray{Y: avg})
			}
		}
	}

	return dst
}

func applyThreshold(src *image.Gray, threshold uint8) *image.Gray {
	bounds := src.Bounds()
	dst := image.NewGray(bounds)

	// Apply simple threshold - no dithering
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := src.GrayAt(x, y).Y
			var newPixel uint8
			if pixel > threshold {
				newPixel = 255
			} else {
				newPixel = 0
			}
			dst.SetGray(x, y, color.Gray{Y: newPixel})
		}
	}

	return dst
}

// Keep Floyd-Steinberg for reference (not currently used)
func applyFloydSteinbergDithering(src *image.Gray) *image.Gray {
	bounds := src.Bounds()
	dst := image.NewGray(bounds)

	// Copy source to destination
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			dst.Set(x, y, src.At(x, y))
		}
	}

	// Apply Floyd-Steinberg dithering
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			oldPixel := dst.GrayAt(x, y).Y
			var newPixel uint8
			if oldPixel > 127 {
				newPixel = 255
			} else {
				newPixel = 0
			}
			dst.SetGray(x, y, color.Gray{Y: newPixel})

			quantError := int(oldPixel) - int(newPixel)

			// Distribute error to neighboring pixels
			if x+1 < bounds.Max.X {
				pixel := dst.GrayAt(x+1, y)
				newVal := clamp(int(pixel.Y) + quantError*7/16)
				dst.SetGray(x+1, y, color.Gray{Y: uint8(newVal)})
			}
			if y+1 < bounds.Max.Y {
				if x-1 >= bounds.Min.X {
					pixel := dst.GrayAt(x-1, y+1)
					newVal := clamp(int(pixel.Y) + quantError*3/16)
					dst.SetGray(x-1, y+1, color.Gray{Y: uint8(newVal)})
				}
				pixel := dst.GrayAt(x, y+1)
				newVal := clamp(int(pixel.Y) + quantError*5/16)
				dst.SetGray(x, y+1, color.Gray{Y: uint8(newVal)})

				if x+1 < bounds.Max.X {
					pixel := dst.GrayAt(x+1, y+1)
					newVal := clamp(int(pixel.Y) + quantError*1/16)
					dst.SetGray(x+1, y+1, color.Gray{Y: uint8(newVal)})
				}
			}
		}
	}

	return dst
}

func clamp(val int) int {
	if val < 0 {
		return 0
	}
	if val > 255 {
		return 255
	}
	return val
}

func cropToContent(img *image.Gray) *image.Gray {
	bounds := img.Bounds()
	minX, minY := bounds.Max.X, bounds.Max.Y
	maxX, maxY := bounds.Min.X, bounds.Min.Y

	// Find bounding box of non-white pixels
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if img.GrayAt(x, y).Y < 255 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}

	// If no content found, return original
	if minX > maxX || minY > maxY {
		return img
	}

	// Add small padding
	pad := 1
	minX = max(bounds.Min.X, minX-pad)
	minY = max(bounds.Min.Y, minY-pad)
	maxX = min(bounds.Max.X-1, maxX+pad)
	maxY = min(bounds.Max.Y-1, maxY+pad)

	// Create cropped image
	cropped := image.NewGray(image.Rect(0, 0, maxX-minX+1, maxY-minY+1))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			cropped.SetGray(x-minX, y-minY, img.GrayAt(x, y))
		}
	}

	return cropped
}

func countPixelAnomalies(img *image.Gray) int {
	// Calculate perimeter-to-area ratio (2D equivalent of surface-area-to-volume)
	// Smoother letters have lower ratios, jagged letters have higher ratios

	// Return ratio scaled by 1000 for integer comparison
	// Lower ratio = smoother letter form
	return int(calculateSurfaceRatio(img) * 1000.0)
}

func calculateSurfaceRatio(img *image.Gray) float64 {
	area := calculateArea(img)
	if area == 0 {
		return 10.0 // Empty glyph: preserve the historical anomaly penalty of 10000.
	}

	return float64(calculatePerimeter(img)) / float64(area)
}

func calculateArea(img *image.Gray) int {
	// Count black pixels (the letter itself)
	bounds := img.Bounds()
	area := 0
	totalPixels := 0
	blackPixels := 0

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			totalPixels++
			pixel := img.GrayAt(x, y).Y
			if pixel == 0 {
				area++
				blackPixels++
			}
		}
	}

	// Debug: uncomment to see what's happening
	// fmt.Printf("Image size: %dx%d, Total pixels: %d, Black pixels: %d\n",
	//     bounds.Dx(), bounds.Dy(), totalPixels, blackPixels)

	return area
}

func calculatePerimeter(img *image.Gray) int {
	// Count edge segments - the number of black/white boundaries
	// Each black pixel contributes edges for each side that touches white
	// An isolated black pixel contributes 4 edges (top, bottom, left, right)
	bounds := img.Bounds()
	perimeter := 0

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if img.GrayAt(x, y).Y == 0 {
				// This is a black pixel, count edges to white neighbors
				// Check 4-connectivity (up, down, left, right)

				// Top edge
				if y == bounds.Min.Y || img.GrayAt(x, y-1).Y == 255 {
					perimeter++
				}

				// Bottom edge
				if y == bounds.Max.Y-1 || img.GrayAt(x, y+1).Y == 255 {
					perimeter++
				}

				// Left edge
				if x == bounds.Min.X || img.GrayAt(x-1, y).Y == 255 {
					perimeter++
				}

				// Right edge
				if x == bounds.Max.X-1 || img.GrayAt(x+1, y).Y == 255 {
					perimeter++
				}
			}
		}
	}

	return perimeter
}

// calculateSmoothness computes the area/perimeter ratio
// Higher values indicate smoother edges (more compact shapes)
// Lower values indicate jagged edges (more perimeter for the same area)
func calculateSmoothness(img *image.Gray) float64 {
	area := calculateArea(img)
	if area == 0 {
		return 0.0 // Empty letter
	}

	perimeter := calculatePerimeter(img)
	if perimeter == 0 {
		return 0.0 // Shouldn't happen, but guard against division by zero
	}

	// Return area/perimeter ratio
	// Higher is better (smoother edges)
	return float64(area) / float64(perimeter)
}

// measureVerticalSymmetry checks if an image is vertically symmetrical
// Returns the number of mismatched pixels (0 = perfectly symmetrical)
func measureVerticalSymmetry(img *image.Gray) int {
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	midX := width / 2

	mismatches := 0

	for y := 0; y < height; y++ {
		for x := 0; x < midX; x++ {
			mirrorX := width - 1 - x
			leftPixel := img.GrayAt(x, y).Y
			rightPixel := img.GrayAt(mirrorX, y).Y

			if leftPixel != rightPixel {
				mismatches++
			}
		}
	}

	return mismatches
}

// measureHorizontalSymmetry checks if an image is horizontally symmetrical
// Returns the number of mismatched pixels (0 = perfectly symmetrical)
func measureHorizontalSymmetry(img *image.Gray) int {
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	midY := height / 2

	mismatches := 0

	for y := 0; y < midY; y++ {
		mirrorY := height - 1 - y
		for x := 0; x < width; x++ {
			topPixel := img.GrayAt(x, y).Y
			bottomPixel := img.GrayAt(x, mirrorY).Y

			if topPixel != bottomPixel {
				mismatches++
			}
		}
	}

	return mismatches
}

// measureRotationalSymmetry compares each pixel pair once under a 180-degree rotation.
func measureRotationalSymmetry(img *image.Gray) int {
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	total := width * height
	mismatches := 0
	for index := 0; index < total/2; index++ {
		x := index % width
		y := index / width
		mirrorIndex := total - 1 - index
		mirrorX := mirrorIndex % width
		mirrorY := mirrorIndex / width
		if img.GrayAt(bounds.Min.X+x, bounds.Min.Y+y).Y != img.GrayAt(bounds.Min.X+mirrorX, bounds.Min.Y+mirrorY).Y {
			mismatches++
		}
	}
	return mismatches
}

// checkLetterSymmetry determines if a letter should be symmetrical and measures it
func checkLetterSymmetry(letter rune, img *image.Gray) SymmetryResult {
	return measureRequestedSymmetry(letter, img, symmetryRequirementsForLetter(letter, Config{}))
}

func checkLetterSymmetryForConfig(letter rune, img *image.Gray, cfg Config) SymmetryResult {
	return measureRequestedSymmetry(letter, img, symmetryRequirementsForLetter(letter, cfg))

}

func measureRequestedSymmetry(letter rune, img *image.Gray, requirements SymmetryRequirements) SymmetryResult {
	result := SymmetryResult{
		Letter:     letter,
		Vertical:   requirements.Vertical,
		Horizontal: requirements.Horizontal,
		Rotational: requirements.Rotational,
		Axis:       symmetryRequirementLabel(requirements),
	}
	if requirements.Vertical {
		result.VerticalError = measureVerticalSymmetry(img)
	}
	if requirements.Horizontal {
		result.HorizontalError = measureHorizontalSymmetry(img)
	}
	if requirements.Rotational {
		result.RotationalError = measureRotationalSymmetry(img)
	}
	result.SymmetryError = result.VerticalError + result.HorizontalError + result.RotationalError
	result.IsSymmetrical = result.Axis == "none" || result.SymmetryError == 0
	return result
}

func symmetryRequirementsForLetter(letter rune, cfg Config) SymmetryRequirements {
	return SymmetryRequirements{
		Vertical:   strings.ContainsRune(defaultVerticalSymmetryLetters+cfg.SymmetryVerticalExtra, letter),
		Horizontal: strings.ContainsRune(defaultHorizontalSymmetryLetters+cfg.SymmetryHorizontalExtra, letter),
		Rotational: strings.ContainsRune(cfg.SymmetryRotational, letter),
	}
}

func addConfiguredSymmetryLetters(cfg *Config) {
	for _, char := range cfg.SymmetryVerticalExtra + cfg.SymmetryHorizontalExtra + cfg.SymmetryRotational {
		if !strings.ContainsRune(cfg.Letters, char) {
			cfg.Letters += string(char)
		}
	}
}

func symmetryRequirementLabel(requirements SymmetryRequirements) string {
	parts := make([]string, 0, 3)
	if requirements.Vertical {
		parts = append(parts, "vertical")
	}
	if requirements.Horizontal {
		parts = append(parts, "horizontal")
	}
	if requirements.Rotational {
		parts = append(parts, "rotational")
	}
	if len(parts) == 0 {
		return "none"
	}
	if len(parts) == 2 && requirements.Vertical && requirements.Horizontal && !requirements.Rotational {
		return "both"
	}
	return strings.Join(parts, "+")
}

func symmetryAxesForLetter(letter rune) (vertical, horizontal bool) {
	requirements := symmetryRequirementsForLetter(letter, Config{})
	return requirements.Vertical, requirements.Horizontal
}

func saveDetailedReport(results []AnalysisResult, cfg Config) {
	reportPath := cfg.OutputDir + "/analysis_report.txt"
	f, err := os.Create(reportPath)
	if err != nil {
		log.Printf("Failed to create report file: %v", err)
		return
	}
	defer f.Close()

	fmt.Fprintf(f, "Font Analysis Report\n")
	fmt.Fprintf(f, "====================\n\n")
	fmt.Fprintf(f, "Font: %s\n", cfg.FontPath)
	fmt.Fprintf(f, "Size Range: %.2f - %.2f (step: %.2f)\n", cfg.MinSize, cfg.MaxSize, cfg.SizeStep)
	fmt.Fprintf(f, "Letters Analyzed: %s\n\n", cfg.Letters)

	fmt.Fprintf(f, "Top 50 Font Sizes (sorted by symmetry, then smoothness):\n")
	fmt.Fprintf(f, "%-8s %-12s %-12s %-12s %-15s\n",
		"Rank", "Font Size", "Symmetry%", "Sym Count", "Smoothness")
	fmt.Fprintf(f, "%s\n", strings.Repeat("-", 100))

	for i := 0; i < 50 && i < len(results); i++ {
		r := results[i]
		fmt.Fprintf(f, "%-8d %-12.2f %-12.1f %-12d %-15.4f\n",
			i+1, r.FontSize, r.SymmetryScore, r.SymmetricalCount,
			r.SmoothnessScore)

		// Add detailed symmetry breakdown for top 10
		if i < 10 {
			fmt.Fprintf(f, "  Symmetry details:\n")
			for _, sym := range r.SymmetryResults {
				if sym.Axis != "none" {
					status := "✓"
					if !sym.IsSymmetrical {
						status = "✗"
					}
					fmt.Fprintf(f, "    %s %c (%s): error=%d\n",
						status, sym.Letter, sym.Axis, sym.SymmetryError)
				}
			}
			fmt.Fprintf(f, "\n")
		}
	}

	fmt.Printf("\nDetailed report saved to: %s\n", reportPath)

	// Save sample images for top 5 sizes
	fmt.Println("Saving sample images for top 5 sizes...")
	for i := 0; i < 5 && i < len(results); i++ {
		saveSampleImages(results[i], cfg)
	}
}

func saveSampleImages(result AnalysisResult, cfg Config) {
	fontBytes, _ := ioutil.ReadFile(cfg.FontPath)
	ttfFont, _ := freetype.ParseFont(fontBytes)

	sizeDir := fmt.Sprintf("%s/size_%.2f", cfg.OutputDir, result.FontSize)
	os.MkdirAll(sizeDir, 0755)

	for _, letter := range cfg.Letters {
		img := renderLetter(ttfFont, letter, result.FontSize, cfg.AntialiasScale)

		filename := fmt.Sprintf("%s/%c_ratio_%d.png", sizeDir, letter, result.LetterScores[letter])
		f, err := os.Create(filename)
		if err != nil {
			continue
		}
		png.Encode(f, img)
		f.Close()
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// generateFontSheets creates font sheets for the top N results
func generateFontSheets(ttfFont *truetype.Font, results []AnalysisResult, cfg Config) {
	sheetsDir := cfg.OutputDir + "/font_sheets"
	if cfg.OutputDir == "" {
		sheetsDir = "font_sheets"
	}

	if err := os.MkdirAll(sheetsDir, 0755); err != nil {
		log.Printf("Failed to create font sheets directory: %v", err)
		return
	}

	fmt.Println("\n" + strings.Repeat("=", 80))
	fmt.Printf("GENERATING FONT SHEETS FOR TOP %d SIZES\n", cfg.TopN)
	fmt.Println(strings.Repeat("=", 80))

	count := min(cfg.TopN, len(results))
	for i := 0; i < count; i++ {
		result := results[i]
		filename := fmt.Sprintf("%s/font_sheet_%.2fpt_rank%d_sym%.0f.png",
			sheetsDir, result.FontSize, i+1, result.SymmetryScore)

		fmt.Printf("Generating #%d: %.2fpt (symmetry: %.0f%%)...",
			i+1, result.FontSize, result.SymmetryScore)

		if err := generateFontSheet(ttfFont, result.FontSize, filename, cfg); err != nil {
			fmt.Printf(" ERROR: %v\n", err)
			continue
		}

		fmt.Printf(" ✓\n")
	}

	fmt.Printf("\n✓ Generated %d font sheets in: %s/\n", count, sheetsDir)
	fmt.Println("\nUpload these to: https://yal.cc/tools/pixel-font/")
	fmt.Println()
}

// generateFontSheet creates a font sheet image for a specific font size
// Layout: 6 rows × 16 columns with 1px spacing, matching the Python implementation
func generateFontSheet(ttfFont *truetype.Font, fontSize float64, outputPath string, cfg Config) error {
	return generateExactFontSheet(ttfFont, fontSize, nil, nil, outputPath, cfg)
}

// generateFontSheetWithSizes renders a sheet on one shared baseline while
// allowing selected glyphs to use a locally optimized size.
func generateFontSheetWithSizes(ttfFont *truetype.Font, fontSize float64, glyphSizes map[rune]float64, outputPath string, cfg Config) error {
	return generateExactFontSheet(ttfFont, fontSize, glyphSizes, nil, outputPath, cfg)
}

func generateFontSheetWithOptions(ttfFont *truetype.Font, fontSize float64, glyphSizes map[rune]float64, mirrorSources map[rune]rune, outputPath string, cfg Config) error {
	return generateExactFontSheet(ttfFont, fontSize, glyphSizes, mirrorSources, outputPath, cfg)
}
