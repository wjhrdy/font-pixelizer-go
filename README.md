# Font Pixelizer

A Go tool that analyzes TrueType fonts to find optimal font sizes for clean pixel-perfect rendering. Perfect for creating pixel fonts, retro games, or any application requiring crisp bitmap text.

## What It Does

Font Pixelizer tests thousands of font sizes to identify which ones produce the cleanest pixelated output. It evaluates fonts based on:

- **Symmetry**: How well symmetrical letters (A, H, M, O, etc.) maintain their symmetry when pixelated
- **Smoothness**: The quality of edges and curves (measured by area-to-perimeter ratio)

The tool generates font sheets compatible with [YellowAfterlife's Pixel Font Converter](https://yal.cc/tools/pixel-font/), making it easy to create bitmap fonts for game engines and other applications.

## ⚠️ Important Notes

> **This tool works best on fonts with symmetrical uppercase letters.** Fonts designed with geometric symmetry (like Space Mono, Courier, or other monospace fonts) will yield the best results. Fonts with stylistic variations or asymmetric letterforms may score lower on symmetry metrics.

> **Manual cleanup is usually required.** While the tool finds optimal sizes, you'll typically need to touch up the generated font sheets to fix minor artifacts, adjust spacing, or refine individual characters. This is normal and expected in pixel font creation.

### Before and After Examples

| Original (Rendered) | After Cleanup |
|---------------------|---------------|
| ![24.53pt original](img/font_sheet_24.53pt_rank1_sym92.png) | ![24.53pt corrected](img/font_sheet_2453pt_rank1_sym92_corrected.png) |
| ![32.69pt original](img/font_sheet_32.69pt_rank8_sym75.png) | ![32.69pt corrected](img/font_sheet_3269pt_rank8_sym75_corrected.png) |

Even high-symmetry results (92%) benefit from manual refinement to achieve pixel-perfect quality.

## Features

- 🔍 Analyzes thousands of font sizes in seconds using parallel processing
- 📊 Ranks results by symmetry and smoothness metrics
- 🖼️ Generates font sheets ready for pixel font conversion
- 🔡 Optionally tunes non-symmetrical glyphs within a small range around the winning global size
- 📝 Creates detailed reports with per-letter analysis
- ⚡ Fast multi-threaded processing

## Installation

### Prerequisites

- Go 1.16 or higher

### Build from Source

```bash
git clone <repository-url>
cd font-pixelizer-go
go build font_pixelizer.go
```

Or run directly:

```bash
go run font_pixelizer.go [flags]
```

## Usage

### Basic Example

```bash
go run font_pixelizer.go -font SpaceMono-Regular.ttf -min 12 -max 64 -step 0.01 -output output_symmetry_regular -sheets -topn 10
```

To analyze a range and directly generate a Playdate `.fnt`/image-table pair
for its highest-ranked size:

```bash
go run . \
  -font UniversCondensed-Bold.ttf \
  -min 12 -max 17 -step 0.05 \
  -output generated/bold \
  -topn 1 -playdate \
  -basename UniversCondensed-Bold-14
```

The generated PNG follows Playdate's required
`name-table-cellWidth-cellHeight.png` convention. The `.fnt` contains matching
glyph widths, negative tracking for glyph overhangs, and TrueType kerning.
When any per-glyph, symmetry-shift, or mirror-pair option is enabled alongside
`-playdate`, the exporter now evaluates glyphs in their actual Playdate
image-table cells and writes the optimized rasters into the final font pair.
It also writes Playdate-specific per-glyph and mirror-pair TSV reports beside
the generated font.

To preserve the winning size for symmetry-critical letters while locally tuning
the other uppercase glyphs within ±0.25 points:

```bash
go run . \
  -font UniversCondensed-Bold.ttf \
  -min 12 -max 17 -step 0.01 \
  -letters ABCDEFGHIJKLMNOPQRSTUVWXYZ \
  -output generated/per-glyph \
  -per-glyph-range 0.25 \
  -per-glyph-extra b \
  -symmetry-shift 1 \
  -symmetry-vertical-extra 'vwx08' \
  -symmetry-horizontal-extra 'cx038' \
  -symmetry-rotational 'Zz' \
  -mirror-pairs '(){}'
```

The local search reuses the candidate sizes from the completed global sweep,
then rerenders only the small winning-size window. Each candidate is drawn in
its real sheet slot and downsampled with the complete sheet geometry, ensuring
that its score describes the exact pixels written to the output PNG. The tool
writes baseline and optimized sheets, a side-by-side preview, and
`per_glyph_report.tsv` under the output directory's `per_glyph/` folder.
When mirror pairs are requested, their characters are added to the analysis
automatically. The cleaner member of each pair is retained and horizontally
mirrored into its partner's cell on the same baseline. `mirror_pair_report.tsv`
records the original best-offset mismatch and the selected source glyph.

### Command-Line Flags

| Flag | Description | Default |
|------|-------------|---------|
| `-font` | Path to TrueType font file (**required**) | - |
| `-min` | Minimum font size to test | `8.0` |
| `-max` | Maximum font size to test | `64.0` |
| `-step` | Font size increment step | `0.01` |
| `-scale` | Antialiasing scale factor | `4` |
| `-letters` | Letters to analyze | `ABCDEFGHIJKLMNOPQRSTUVWXYZ` |
| `-output` | Directory to save results | - |
| `-sheets` | Generate font sheets for top N sizes | `false` |
| `-topn` | Number of top results to generate sheets for | `10` |
| `-verbose` | Print detailed progress | `false` |
| `-playdate` | Generate Playdate `.fnt` and image-table PNG pairs for the top results | `false` |
| `-basename` | Base name for generated Playdate font files | Input font name |
| `-charset` | Characters included in generated Playdate fonts | Printable ASCII |
| `-threshold` | Glyph opacity threshold from 0–255 | `128` |
| `-per-glyph-range` | Search radius around the winning global size for each glyph (`0` keeps base sizes; mirroring can still run) | `0` |
| `-per-glyph-extra` | Additional glyphs to optimize without including them in the global-size ranking (for example, `abcdefghijklmnopqrstuvwxyz`) | Empty |
| `-per-glyph-all` | Also tune letters currently protected by the symmetry analysis | `false` |
| `-per-glyph-weight-penalty` | Cost for proportional changes in a glyph's ink area | `1.0` |
| `-per-glyph-bounds-penalty` | Cost for every pixel of width or height drift | `0.15` |
| `-symmetry-shift` | High-resolution pixel shift tried along each symmetry-relevant axis | `0` |
| `-symmetry-vertical-extra` | Additional glyphs expected to mirror left-to-right; they join the analyzed character set automatically | Empty |
| `-symmetry-horizontal-extra` | Additional glyphs expected to mirror top-to-bottom; they join the analyzed character set automatically | Empty |
| `-symmetry-rotational` | Glyphs expected to remain identical after a 180° rotation; they join the analyzed character set automatically | Empty |
| `-mirror-pairs` | Ordered glyph pairs to make exact horizontal mirrors, such as `(){}[]` | Empty |
| `-mirror-shift` | Horizontal high-resolution pixel shift tried on mirror-pair members before replacing one (`1` is 0.25 output pixels at 4× scale) | `1` |

### Example Output

```
Analyzing font: SpaceMono-Regular.ttf
Size range: 12.00 - 64.00 (step: 0.01)
Letters: ABCDEFGHIJKLMNOPQRSTUVWXYZ
Total sizes to test: 5201

================================================================================
TOP 20 FONT SIZES (sorted by symmetry, then smoothness)
================================================================================
Rank     Font Size    Symmetry%    Sym Count    Smoothness     
--------------------------------------------------------------------------------
1        22.89        91.7         11           0.7994         
2        41.67        83.3         10           1.4539         
3        35.14        83.3         10           1.2627         
4        25.34        83.3         10           0.9004         
5        25.33        83.3         10           0.8991         
...

================================================================================
RECOMMENDED FONT SIZES FOR CLEAN PIXELIZATION
================================================================================

Best 10 sizes overall:
  22.89 (sym: 92%),   41.67 (sym: 83%),   35.14 (sym: 83%),   25.34 (sym: 83%),   25.33 (sym: 83%),   23.70 (sym: 83%),   22.88 (sym: 83%),   13.92 (sym: 83%),   62.10 (sym: 75%),   61.28 (sym: 75%)

Detailed report saved to: output_symmetry_regular/analysis_report.txt
Saving sample images for top 5 sizes...

================================================================================
GENERATING FONT SHEETS FOR TOP 10 SIZES
================================================================================
Generating #1: 22.89pt (symmetry: 92%)... ✓
Generating #2: 41.67pt (symmetry: 83%)... ✓
...
✓ Generated 10 font sheets in: output_symmetry_regular/font_sheets/

Upload these to: https://yal.cc/tools/pixel-font/
```

## Output Files

When you specify an output directory, the tool generates:

### 1. Analysis Report
`analysis_report.txt` - Detailed ranking of top 50 font sizes with symmetry breakdowns

### 2. Sample Images (Top 5 Sizes)
Individual letter images for the top 5 sizes:
```
output_dir/
  size_22.89/
    A_ratio_779.png
    B_ratio_662.png
    ...
```

### 3. Font Sheets (if `-sheets` flag is used)
Ready-to-use font sheets in the format required by pixel font tools:
```
output_dir/
  font_sheets/
    font_sheet_22.89pt_rank1_sym92.png
    font_sheet_41.67pt_rank2_sym83.png
    ...
```

## How It Works

1. **Rendering**: Each letter is rendered at high resolution with antialiasing, then downsampled and thresholded to create clean black-and-white pixels

2. **Symmetry Analysis**: Built-in uppercase expectations are checked
   pixel-by-pixel (A, H, I, M, O, T, V, W, X, and Y vertically; C, D, E, H,
   I, O, and X horizontally). Optional vertical, horizontal, and 180°
   rotational sets can add lowercase letters, numerals, or font-specific forms.
   A glyph may belong to multiple sets, and must satisfy every requested
   symmetry to count as exact.

3. **Smoothness Calculation**: The area-to-perimeter ratio measures how clean the edges are (higher = smoother)

4. **Ranking**: Results are sorted first by symmetry percentage, then by smoothness score

5. **Optional Local Search**: For each non-symmetry-critical glyph, the tool
   rerenders each size in `winning size ± per-glyph-range` in that glyph's real
   output-sheet cell. It selects the exact exported raster with the lowest
   perimeter/area ratio plus configurable ink-area and bounds-drift penalties.
   Equal scores prefer the global size. Symmetry-critical glyphs are excluded
   from this compactness search unless `-per-glyph-all` is supplied; the
   separate symmetry pass below may still choose a nearby size that strictly
   improves their symmetry.

   Characters supplied through `-per-glyph-extra` join this local pass without
   influencing the global winning size. This makes it possible to opt lowercase
   glyphs in selectively while keeping an uppercase-focused global analysis.

6. **Optional Symmetry Alignment**: For self-mirrored glyphs, the tool can try
   small origin changes only along the relevant axis: horizontal movement for
   vertically symmetric glyphs and vertical movement for horizontally symmetric
   glyphs. Glyphs expected to have both symmetries (H, I, O, and X) search all
   horizontal/vertical shift combinations in the configured range. Rotational
   glyphs also search both axes because either coordinate can move the rotation
   center. The symmetry
   pass also checks nearby sizes from `-per-glyph-range`, prioritizing exact
   symmetry and then the smallest size/position change. A candidate is retained
   only when it reduces pixel symmetry error while preserving raster height; its
   width may grow or shrink. Asymmetric glyphs are never shifted.

7. **Optional Pair Alignment and Mirroring**: For each pair supplied through
   `-mirror-pairs`, the tool first tries small horizontal origin shifts that
   preserve both raster bounds. It accepts shifts only when they make the
   original glyphs exact mirrors. If alignment alone cannot do that, the
   lower-scoring member becomes the source and its exact horizontal mirror
   replaces the partner. Ordinary glyphs are never position-shifted.

## Use Cases

- 🎮 **Game Development**: Find perfect pixel font sizes for retro-style games
- 🖥️ **UI Design**: Create crisp bitmap fonts for low-resolution displays
- 🎨 **Pixel Art**: Generate clean text for pixel art projects
- 📱 **Embedded Systems**: Optimize fonts for small screens and limited resources

## Converting to Bitmap Fonts

After generating font sheets:

1. Upload the PNG files to [YellowAfterlife's Pixel Font Converter](https://yal.cc/tools/pixel-font/)
2. Configure spacing and character mapping as needed
3. Export to your desired format (BMFont, JSON, etc.)

## Tips for Best Results

- **Step Size**: Use `0.01` for comprehensive analysis, or `0.1` for faster results
- **Size Range**: Start with common ranges like 8-32pt for small fonts, 32-64pt for larger ones
- **Monospace Fonts**: Work best for pixel-perfect rendering (e.g., Space Mono, Courier)
- **Symmetry**: Higher symmetry scores (>80%) generally produce cleaner pixel fonts

## Performance

- Analyzes ~5000 font sizes in under a minute on modern hardware
- Uses 8 parallel workers for efficient processing
- Memory-efficient rendering and analysis

## License

MIT License

## Credits

Inspired by the need for clean pixel fonts and the excellent [Pixel Font Converter](https://yal.cc/tools/pixel-font/) by YellowAfterlife.

## Contributing

Contributions welcome! Feel free to open issues or submit pull requests.
