package subtitles

import (
	"strconv"
	"strings"
	"unicode"
)

const (
	hookStyleName = "Hook"
	// hookLayer draws the hook title above the subtitles and the exercise titles.
	hookLayer = 2
	// minHookKeyRunes: a word shorter than this is not the hook's key word (unless it has a digit).
	minHookKeyRunes = 5
	millisPerSecond = 1000
	// minHookShrinkScale: the longest hook of the select animation made smaller as a whole (\fscx and \fscy) to fit
	// its lines, no smaller than this.
	minHookShrinkScale = 60
)

// HookStyle is the look of the hook title: text over the first seconds of the reel, at the subtitles' edge (at the
// top by default; at the top for subtitles in the middle). While it is shown, the subtitles stand right under it
// (above it at the bottom), clear of it.
type HookStyle struct {
	TextStyle

	// Highlight colors one key word of the hook (a number with its word, otherwise the longest word); empty: none.
	Highlight string
	// Box is the color of a plate under the lines, "#RRGGBBAA"; empty: none, the outline and the shadow of the
	// subtitles. BoxPadding is the plate around the text, in pixels.
	Box        string
	BoxPadding float64
	// Fade in and out, in milliseconds.
	Fade int
	// Gap between the hook and the subtitles shown with it, in pixels.
	Gap int
	// CharWidth is the average width of a character in font sizes, for the estimate of a line (as layout.char_width).
	CharWidth float64
	// Shadow of the hook and the screen notes (no box): stronger in the word layout, where no vignette is under them.
	Shadow Border
	// Margin from the edge of the hook (the top); 0: the subtitles' margin.
	Margin int
	// MarginSide on the left and the right; 0: the subtitles' one.
	MarginSide int
	// FitScale (the select animation): the hook takes the fewest lines that keep it at least this large, percent (a
	// longer hook is made smaller as a whole rather than given one more line); 0: 93.
	FitScale int

	// fitMargin: the lines are fitted to the room as if this many times wider (fitScaleOf); 0 — as estimated. The
	// explicit path's (ExplicitStyle, explicitWidthMargin).
	fitMargin float64
}

// hookMarginSide is the side margin of the hook, the screen notes and the section headings.
func (s *Style) hookMarginSide() int {
	if s.Hook.MarginSide > 0 {
		return s.Hook.MarginSide
	}

	return s.Layout.MarginSide
}

// hookPosition is the edge the hook stands at: the subtitles' one, the top for subtitles in the middle and in the word
// layout.
func (s *Style) hookPosition() Position {
	if s.Layout.Position == BottomPosition && !s.wordMode() {
		return BottomPosition
	}

	return TopPosition
}

// hookMargin is the distance of the hook from its edge: its own margin, or the subtitles' one.
func (s *Style) hookMargin() int {
	if s.Hook.Margin > 0 {
		return s.Hook.Margin
	}

	if s.hookPosition() == BottomPosition {
		return s.Layout.MarginBottom
	}

	return s.Layout.MarginTop
}

// writeHookWords writes the words [line[0], line[1]) with the key words in the highlight color.
func writeHookWords(b *strings.Builder, words []string, line, key [2]int, h *HookStyle) {
	for i := line[0]; i < line[1]; i++ {
		if i > line[0] {
			b.WriteByte(' ')
		}

		highlighted := h.Highlight != "" && i >= key[0] && i < key[1]
		if highlighted && (i == line[0] || i == key[0]) {
			b.WriteString(`{\1c` + assOverrideColor(h.Highlight) + `\1a` + assOverrideAlpha(h.Highlight) + `}`)
		}

		b.WriteString(escapeText(words[i]))

		if highlighted && (i+1 == line[1] || i+1 == key[1]) {
			b.WriteString(`{\1c` + assOverrideColor(h.Color) + `\1a` + assOverrideAlpha(h.Color) + `}`)
		}
	}
}

// hookKey is the key word of the hook as [from, to) of its words: a number with the word after it («10 МИНУТ»),
// otherwise the longest word of at least minHookKeyRunes letters (the first of equal ones); [0, 0) without one.
func hookKey(words []string) [2]int {
	for i, w := range words {
		if !strings.ContainsFunc(w, unicode.IsDigit) {
			continue
		}

		// A number alone is the key word with the word after it: «10 МИНУТ».
		if i+1 < len(words) && !strings.ContainsFunc(w, unicode.IsLetter) &&
			!strings.ContainsFunc(words[i+1], unicode.IsDigit) {
			return [2]int{i, i + 2}
		}

		return [2]int{i, i + 1}
	}

	best, bestLen := 0, 0

	for i, w := range words {
		if n := letterCount(w); n >= minHookKeyRunes && n > bestLen {
			best, bestLen = i, n
		}
	}

	if bestLen == 0 {
		return [2]int{}
	}

	return [2]int{best, best + 1}
}

func letterCount(w string) int {
	n := 0

	for _, r := range w {
		if unicode.IsLetter(r) {
			n++
		}
	}

	return n
}

// charsScale squeezes a line of chars characters into maxChars (\fscx), no narrower than minScaleX.
func charsScale(chars, maxChars int) int {
	if chars <= maxChars {
		return fullScaleX
	}

	return max(percentBase*maxChars/chars, minScaleX)
}

// hookStyleLine is the style of the hook at the hook's edge: on its plate when the style has one, otherwise with the
// outline of the subtitles and its own shadow.
func hookStyleLine(style *Style) string {
	h := &style.Hook
	alignment, marginV := placement(&Layout{
		Position: style.hookPosition(), MarginTop: style.hookMargin(), MarginBottom: style.hookMargin(),
	})

	borderStyle, outlineColor, outline := outlineBorderStyle, style.Outline.Color, style.Outline.Size
	shadowColor, shadow := h.Shadow.Color, h.Shadow.Size

	if h.Box != "" {
		borderStyle, outlineColor, outline, shadow = boxBorderStyle, h.Box, h.BoxPadding, 0
	}

	bold := 0
	if h.Bold {
		bold = assBold
	}

	fields := []string{
		hookStyleName, h.Font, strconv.Itoa(h.Size),
		assColor(h.Color), assColor(h.Color), assColor(outlineColor), assColor(shadowColor),
		strconv.Itoa(bold), "0", "0", "0", "100", "100", "0", "0", strconv.Itoa(borderStyle),
		formatFloat(outline), formatFloat(shadow),
		strconv.Itoa(alignment), strconv.Itoa(style.hookMarginSide()), strconv.Itoa(style.hookMarginSide()),
		strconv.Itoa(marginV), "1",
	}

	return "Style: " + strings.Join(fields, ",")
}

// The shade under the subtitles shown with the hook: the vignette is static (burned by ffmpeg) and reaches only the
// usual place of the subtitles, so while they stand under the hook an ASS drawing darkens the frame down to them.
const (
	shadeStyleName = "Shade"
	// assBlack is opaque black in the ASS &HAABBGGRR form.
	assBlack = "&H00000000"
)

// shadeStyleLine is the style of the shade drawing: black, no outline or shadow (the text font only keeps libass from
// looking for another one).
func shadeStyleLine(style *Style) string {
	fields := []string{
		shadeStyleName, style.Text.Font, strconv.Itoa(style.Text.Size),
		assBlack, assBlack, assBlack, assBlack,
		"0", "0", "0", "0", "100", "100", "0", "0", strconv.Itoa(outlineBorderStyle), "0", "0",
		strconv.Itoa(topAlignment), "0", "0", "0", "1",
	}

	return "Style: " + strings.Join(fields, ",")
}
