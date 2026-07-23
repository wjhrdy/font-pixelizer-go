package main

import (
	"image"
	"image/color"
	"os"
	"testing"

	"github.com/golang/freetype"
)

func TestParseMirrorPairs(t *testing.T) {
	pairs, err := parseMirrorPairs("(){}")
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 2 || pairs[0] != (mirrorPair{left: '(', right: ')'}) || pairs[1] != (mirrorPair{left: '{', right: '}'}) {
		t.Fatalf("parseMirrorPairs() = %#v", pairs)
	}
	if _, err := parseMirrorPairs("({}"); err == nil {
		t.Fatal("parseMirrorPairs() accepted an incomplete pair")
	}
}

func TestMirrorPairHorizontalShiftCanAlignParentheses(t *testing.T) {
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
	leftShift, rightShift, found := findExactMirrorPairShifts(
		ttfFont, mirrorPair{left: '(', right: ')'}, 14.18, 14.15, 1, layout,
	)
	if !found || leftShift != 0 || rightShift != -1 {
		t.Fatalf("findExactMirrorPairShifts() = (%d,%d,%t); want (0,-1,true)", leftShift, rightShift, found)
	}
}

func TestMirroredMismatchAllowsOffset(t *testing.T) {
	left := image.NewGray(image.Rect(0, 0, 4, 4))
	right := image.NewGray(image.Rect(0, 0, 5, 4))
	fillWhite(left)
	fillWhite(right)
	left.SetGray(0, 0, color.Gray{Y: 0})
	left.SetGray(1, 1, color.Gray{Y: 0})
	// mirror(left) occupies (3,0), (2,1); right is shifted left by one.
	right.SetGray(2, 0, color.Gray{Y: 0})
	right.SetGray(1, 1, color.Gray{Y: 0})

	mismatch, dx, dy := mirroredMismatch(left, right, 2)
	if mismatch != 0 || dx != -1 || dy != 0 {
		t.Fatalf("mirroredMismatch() = %d at (%d,%d); want 0 at (-1,0)", mismatch, dx, dy)
	}
}

func fillWhite(img *image.Gray) {
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			img.SetGray(x, y, color.Gray{Y: 255})
		}
	}
}
