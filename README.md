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

2. **Symmetry Analysis**: Letters that should be symmetrical (A, H, M, O, V, W, X, Y, T for vertical; C, D, E for horizontal) are checked pixel-by-pixel

3. **Smoothness Calculation**: The area-to-perimeter ratio measures how clean the edges are (higher = smoother)

4. **Ranking**: Results are sorted first by symmetry percentage, then by smoothness score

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
