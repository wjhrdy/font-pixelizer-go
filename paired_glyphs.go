package main

import (
	"fmt"
	"image"
	"math"
	"os"
	"strings"

	"github.com/golang/freetype/truetype"
)

type mirrorPair struct {
	left  rune
	right rune
}

type mirrorPairSelection struct {
	pair                  mirrorPair
	source                rune
	target                rune
	size                  float64
	originalExactMismatch int
	originalMismatch      int
	originalOffsetX       int
	originalOffsetY       int
	leftShift             int
	rightShift            int
	alignedByShift        bool
	forced                bool
}

func parseMirrorPairs(value string) ([]mirrorPair, error) {
	runes := []rune(value)
	if len(runes)%2 != 0 {
		return nil, fmt.Errorf("mirror-pairs must contain complete pairs; got %q", value)
	}
	pairs := make([]mirrorPair, 0, len(runes)/2)
	seen := make(map[rune]bool)
	for index := 0; index < len(runes); index += 2 {
		left, right := runes[index], runes[index+1]
		if left == right {
			return nil, fmt.Errorf("mirror pair %q uses the same glyph twice", string(runes[index:index+2]))
		}
		if seen[left] || seen[right] {
			return nil, fmt.Errorf("glyph appears in more than one mirror pair: %q", string(runes[index:index+2]))
		}
		seen[left], seen[right] = true, true
		pairs = append(pairs, mirrorPair{left: left, right: right})
	}
	return pairs, nil
}

func chooseMirrorSources(ttfFont *truetype.Font, optimizations []glyphOptimization, sizes map[rune]float64, cfg Config, layout fontSheetLayout) ([]mirrorPairSelection, map[rune]rune, map[rune]image.Point) {
	renderer := func(char rune, fontSize float64, offset image.Point) *image.Gray {
		return renderGlyphCellAtOffset(ttfFont, char, fontSize, offset, layout)
	}
	return chooseMirrorSourcesWithRenderer(optimizations, sizes, cfg, renderer)
}

func chooseMirrorSourcesWithRenderer(optimizations []glyphOptimization, sizes map[rune]float64, cfg Config, renderer glyphCellRenderer) ([]mirrorPairSelection, map[rune]rune, map[rune]image.Point) {
	pairs, _ := parseMirrorPairs(cfg.MirrorPairs) // Configuration was validated before analysis.
	byChar := make(map[rune]glyphOptimization, len(optimizations))
	for _, item := range optimizations {
		byChar[item.char] = item
	}

	selections := make([]mirrorPairSelection, 0, len(pairs))
	mirrorSources := make(map[rune]rune, len(pairs))
	offsets := make(map[rune]image.Point, len(pairs)*2)
	for _, pair := range pairs {
		left, leftOK := byChar[pair.left]
		right, rightOK := byChar[pair.right]
		if !leftOK || !rightOK {
			continue
		}

		source, target := pair.left, pair.right
		sourceItem := left
		if right.chosenObjective < left.chosenObjective ||
			(math.Abs(right.chosenObjective-left.chosenObjective) <= 1e-12 && right.chosenRatio < left.chosenRatio) {
			source, target = pair.right, pair.left
			sourceItem = right
		}

		leftImage := renderer(pair.left, left.chosenSize, image.Point{})
		rightImage := renderer(pair.right, right.chosenSize, image.Point{})
		exactMismatch, _, _ := mirroredMismatch(leftImage, rightImage, 0)
		mismatch, offsetX, offsetY := mirroredMismatch(leftImage, rightImage, 2)
		leftShift, rightShift, shiftFound := findExactMirrorPairShiftsWithRenderer(
			pair, left.chosenSize, right.chosenSize, cfg.MirrorShift, renderer,
		)
		alignedByShift := shiftFound && (leftShift != 0 || rightShift != 0)
		if alignedByShift {
			offsets[pair.left] = image.Pt(leftShift, 0)
			offsets[pair.right] = image.Pt(rightShift, 0)
		} else if exactMismatch > 0 {
			mirrorSources[target] = source
			sizes[target] = sourceItem.chosenSize
		}
		selections = append(selections, mirrorPairSelection{
			pair: pair, source: source, target: target, size: sourceItem.chosenSize,
			originalExactMismatch: exactMismatch,
			originalMismatch:      mismatch, originalOffsetX: offsetX, originalOffsetY: offsetY,
			leftShift: leftShift, rightShift: rightShift, alignedByShift: alignedByShift,
			forced: exactMismatch > 0 && !alignedByShift,
		})
	}
	return selections, mirrorSources, offsets
}

func findExactMirrorPairShifts(ttfFont *truetype.Font, pair mirrorPair, leftSize, rightSize float64, radius int, layout fontSheetLayout) (int, int, bool) {
	renderer := func(char rune, fontSize float64, offset image.Point) *image.Gray {
		return renderGlyphCellAtOffset(ttfFont, char, fontSize, offset, layout)
	}
	return findExactMirrorPairShiftsWithRenderer(pair, leftSize, rightSize, radius, renderer)
}

func findExactMirrorPairShiftsWithRenderer(pair mirrorPair, leftSize, rightSize float64, radius int, renderer glyphCellRenderer) (int, int, bool) {
	leftImages := make(map[int]*image.Gray, radius*2+1)
	rightImages := make(map[int]*image.Gray, radius*2+1)
	_, leftBaseMetrics := analyzeGlyphRaster(renderer(pair.left, leftSize, image.Point{}))
	_, rightBaseMetrics := analyzeGlyphRaster(renderer(pair.right, rightSize, image.Point{}))
	for shift := -radius; shift <= radius; shift++ {
		left := renderer(pair.left, leftSize, image.Pt(shift, 0))
		_, leftMetrics := analyzeGlyphRaster(left)
		if leftMetrics.Width == leftBaseMetrics.Width && leftMetrics.Height == leftBaseMetrics.Height {
			leftImages[shift] = left
		}
		right := renderer(pair.right, rightSize, image.Pt(shift, 0))
		_, rightMetrics := analyzeGlyphRaster(right)
		if rightMetrics.Width == rightBaseMetrics.Width && rightMetrics.Height == rightBaseMetrics.Height {
			rightImages[shift] = right
		}
	}

	bestLeft, bestRight := 0, 0
	bestDistance := math.MaxInt
	found := false
	for leftShift, leftImage := range leftImages {
		for rightShift, rightImage := range rightImages {
			mismatch, _, _ := mirroredMismatch(leftImage, rightImage, 0)
			if mismatch != 0 {
				continue
			}
			distance := absInt(leftShift) + absInt(rightShift)
			if !found || distance < bestDistance ||
				(distance == bestDistance && (leftShift < bestLeft || leftShift == bestLeft && rightShift < bestRight)) {
				bestLeft, bestRight, bestDistance, found = leftShift, rightShift, distance, true
			}
		}
	}
	return bestLeft, bestRight, found
}

// mirroredMismatch compares mirror(left) with right and permits a small integer
// offset. It counts the symmetric difference of the two black-pixel sets.
func mirroredMismatch(left, right *image.Gray, maxOffset int) (int, int, int) {
	leftPixels := blackPixelSet(left, true)
	rightPixels := blackPixelSet(right, false)
	best := math.MaxInt
	bestX, bestY := 0, 0
	for dy := -maxOffset; dy <= maxOffset; dy++ {
		for dx := -maxOffset; dx <= maxOffset; dx++ {
			mismatch := 0
			for point := range leftPixels {
				shifted := image.Pt(point.X+dx, point.Y+dy)
				if !rightPixels[shifted] {
					mismatch++
				}
			}
			for point := range rightPixels {
				shiftedBack := image.Pt(point.X-dx, point.Y-dy)
				if !leftPixels[shiftedBack] {
					mismatch++
				}
			}
			if mismatch < best {
				best, bestX, bestY = mismatch, dx, dy
			}
		}
	}
	if best == math.MaxInt {
		return 0, 0, 0
	}
	return best, bestX, bestY
}

func blackPixelSet(img *image.Gray, mirrorHorizontal bool) map[image.Point]bool {
	pixels := make(map[image.Point]bool)
	width := img.Bounds().Dx()
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < width; x++ {
			if img.GrayAt(x, y).Y != 0 {
				continue
			}
			pointX := x
			if mirrorHorizontal {
				pointX = width - 1 - x
			}
			pixels[image.Pt(pointX, y)] = true
		}
	}
	return pixels
}

func writeMirrorPairReport(path string, selections []mirrorPairSelection) error {
	var report strings.Builder
	report.WriteString("pair\tsource\ttarget\tsize\toriginal_exact_mismatch\tbest_original_mismatch\toriginal_offset_x\toriginal_offset_y\tleft_shift_high_res\tright_shift_high_res\taligned_by_shift\tmirror_applied\tfinal_mismatch\n")
	for _, selection := range selections {
		fmt.Fprintf(&report, "%c%c\t%c\t%c\t%.4f\t%d\t%d\t%d\t%d\t%d\t%d\t%t\t%t\t0\n",
			selection.pair.left, selection.pair.right, selection.source, selection.target,
			selection.size, selection.originalExactMismatch, selection.originalMismatch,
			selection.originalOffsetX, selection.originalOffsetY, selection.leftShift, selection.rightShift,
			selection.alignedByShift, selection.forced)
	}
	if err := os.WriteFile(path, []byte(report.String()), 0644); err != nil {
		return fmt.Errorf("write mirror-pair report: %w", err)
	}
	return nil
}

func printMirrorPairSummary(selections []mirrorPairSelection) {
	if len(selections) == 0 {
		return
	}
	fmt.Println("Mirrored pairs:")
	for _, selection := range selections {
		if selection.alignedByShift && (selection.leftShift != 0 || selection.rightShift != 0) {
			fmt.Printf("  %c%c: aligned exactly with horizontal high-resolution shifts %+d,%+d (mismatch %d → 0)\n",
				selection.pair.left, selection.pair.right, selection.leftShift, selection.rightShift,
				selection.originalExactMismatch)
			continue
		}
		if !selection.forced {
			fmt.Printf("  %c%c: already exact at the selected sizes (mismatch 0)\n",
				selection.pair.left, selection.pair.right)
			continue
		}
		fmt.Printf("  %c%c: source %c at %.2f, replaced %c (mismatch %d at offset %+d,%+d → 0)\n",
			selection.pair.left, selection.pair.right, selection.source, selection.size,
			selection.target, selection.originalMismatch, selection.originalOffsetX, selection.originalOffsetY)
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
