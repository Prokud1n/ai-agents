package subtitles

import (
	"math"
)

const (
	wordStyleName = "Word"
	// topLeftAlignment is ASS \an7: the text is placed by its top left corner.
	topLeftAlignment = 7
	defaultWordBoxX  = 140
	defaultWordBoxY  = 600
	defaultWordWidth = 560
)

// WordBoxStyle is the look and the place of the word layout: one word at a time on an opaque plate (ASS BorderStyle 3:
// libass draws the plate around the glyphs of the word, Padding px wider on every side, so it always fits the word),
// its top left corner at X, Y; a word wider than MaxWidth (the plate included) is squeezed (\fscx).
type WordBoxStyle struct {
	TextStyle

	// Box is the color of the plate, "#RRGGBB[AA]"; Padding its margin around the text, px.
	Box     string
	Padding float64
	// X and Y are the top left corner of the plate, px of the 1080×1920 frame; MaxWidth its widest.
	X        int
	Y        int
	MaxWidth int
}

func defaultWordBox() WordBoxStyle {
	return WordBoxStyle{
		TextStyle: TextStyle{Font: defaultFont, Size: 48, Color: "#111111"},
		Box:       white,
		Padding:   9,
		X:         defaultWordBoxX, Y: defaultWordBoxY, MaxWidth: defaultWordWidth,
	}
}

// wordStyleLine is the style of the word layout: the text on an opaque plate of the box color (BorderStyle 3 fills
// the outline, Padding wide, with OutlineColour), placed by its top left corner inside the plate.
func wordStyleLine(style *Style) string {
	w := &style.WordBox
	padding := int(math.Round(w.Padding))
	spec := styleSpec{
		name: wordStyleName, text: &w.TextStyle, outline: w.Box, back: w.Box, borderStyle: boxBorderStyle,
		outlineSize: w.Padding, alignment: topLeftAlignment, marginL: w.X + padding,
		marginR: max(FrameWidth-w.X-w.MaxWidth+padding, 0), marginV: w.Y + padding,
	}

	return spec.line()
}
