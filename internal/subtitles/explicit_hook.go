package subtitles

import (
	"fmt"
	"math"
	"strings"
)

// The hook and the topic of reel render (W2.2): larger than the product's hook, with a dark soft shadow, as in the
// trainer's reel (its capitals about 90 px high, a line up to about 90 % of the width); the subtitles shown with them
// stand under their lines. The product's style (BurnSubtitles, style.yaml) does not change: these are the explicit
// path's own (ExplicitStyle).
const (
	// explicitHookGrowth: the hook of reel render is this much larger than the trainer's style's.
	explicitHookGrowth = 1.25
	// explicitHookSide: the hook's lines take up to 90 % of the width of the frame.
	explicitHookSide = 54
	// explicitWidthMargin: the lines of the hook are fitted to the room as if 1 % wider than estimated — libass draws
	// them 0.4–0.7 % wider on the CI (TestHookWidthWithFFmpeg), so a line fitted exactly would pass 90 % of the width.
	explicitWidthMargin = 1.01
	// explicitTextBottom: the hook (or the topic) with the subtitles under it stays in the top this share of the frame
	// (over the face: at hook.zoom 1.3 it is at about 30–60 % of the height); when they do not fit, the hook moves up to
	// the top line and is made smaller, the subtitles are never pushed lower.
	explicitTextBottom = 0.38
	// The soft shadow of the hook: a dark copy of its text under it, blurred and moved down and right.
	hookShadowColor = "#000000A6" // 65 % black
	hookShadowBlur  = 6
	hookShadowShift = 4.0 // px
)

// ExplicitStyle is the style of reel render: the trainer's (DefaultStyle) with the larger hook and topic of W2.2.
//
// The width of its lines is the sum of the advances of Fira Sans Extra Condensed ExtraBold (hookTextWidth) with no
// correction (W2.3): libass draws a line from the left edge of its first letter to the right edge of its last one at
// 0.99–1.01 of it (the render of 04.12: 16 capitals at 88 % estimated 895 px, drawn 886; TestHookWidthWithFFmpeg on
// the CI: 1.004–1.007, kept within 3 %). The correction of 0.82 of W2.2 was taken on a line already drawn at 82 %
// (967 × 0.82 = 792): it took the hook for narrower than it is, and libass wrapped a line that «fit» into one more.
func ExplicitStyle() Style {
	style := DefaultStyle()
	style.Hook.Size = int(math.Round(float64(style.Hook.Size) * explicitHookGrowth))
	style.Hook.MarginSide = explicitHookSide
	style.Hook.fitMargin = explicitWidthMargin

	return style
}

// ExplicitLineFit is how a line of the hook or of a topic title of reel render fits the frame (W2.3): Width at the full
// size of the hook and Room between its side margins (90 % of the width), px; MinScale is the smallest scale render
// draws them at, percent.
type ExplicitLineFit struct {
	Width    float64
	Room     float64
	MinScale int
}

// Fits: the line takes at most Room at MinScale (with explicitWidthMargin, as render fits it). A wider one is drawn
// wider than the room: libass never wraps the lines of the hook (\q2).
func (f ExplicitLineFit) Fits() bool {
	return f.Width*explicitWidthMargin*float64(f.MinScale)/percentBase <= f.Room
}

// Scale is the scale (percent) at which render fits the line to the room (fitScaleOf).
func (f ExplicitLineFit) Scale() int {
	return int(math.Floor(percentBase * f.Room / max(f.Width*explicitWidthMargin, 1)))
}

// FitExplicitLine measures a line of the hook or of a topic title in the style of reel render (ExplicitStyle); a line
// of the typewriter hook is measured with its two cursors (cursorWords), as render fits it.
func FitExplicitLine(line string, typewriter bool) ExplicitLineFit {
	style := ExplicitStyle()

	text := strings.ToUpper(line)
	if typewriter {
		text = typewriterCursor + text + typewriterCursor
	}

	return ExplicitLineFit{
		Width: style.hookTextWidth(text), Room: float64(FrameWidth - 2*style.hookMarginSide()),
		MinScale: style.hookMinScale(),
	}
}

// textBlock is the hook or the topic at its place: its words and lines, the selection (scale and center) and the
// margin of the subtitles shown with it (under its lines).
type textBlock struct {
	words     []string
	lines     [][2]int
	sel       selection
	subtitles int
}

// bottom is the lowest point of the lines of the block, px.
func (t *textBlock) bottom(style *Style) float64 {
	return t.sel.center.y + blockHeight(len(t.lines), t.sel.scale, style)/2
}

// blockHeight is the height of lines of the hook's font at the scale (percent), px.
func blockHeight(lines, scale int, style *Style) float64 {
	return float64(lines*style.Hook.Size) * float64(scale) / percentBase
}

// blockOf places the hook (or the topic) of the lines (the words of their width: with the cursors of the typewriter)
// shown from start to end over the subtitles: as selectionOf, but its bottom always within explicitTextBottom of the
// frame (over the face), with room under it for the most lines of the subtitles shown with it and hook.gap — moved up
// (not over the top line and hook.gap), then made smaller. The subtitles shown with it stand hook.gap under it, not
// over their own place.
func blockOf(words []string, lines [][2]int, span ExplicitSpan, subs []ExplicitSubtitle, style *Style) *textBlock {
	block := &textBlock{words: words, lines: lines, sel: selectionOf(words, lines, style)}
	if style.hookPosition() == BottomPosition {
		return block
	}

	shown := 0

	for _, s := range subs {
		if s.Start < span.End && span.Start < s.End && s.End > s.Start {
			shown = max(shown, lineCount(s.Text))
		}
	}

	limit := explicitTextBottom * FrameHeight
	if shown > 0 {
		limit -= float64(style.Hook.Gap) + float64(shown*style.Text.Size)*lineHeightFactor
	}

	scale := block.sel.scale
	height := func(scale int) float64 { return blockHeight(len(lines), scale, style) }
	top := block.sel.center.y - height(scale)/2

	if top+height(scale) > limit {
		top = max(float64(topbarBottom(style)+style.Hook.Gap), limit-height(scale))

		if top+height(scale) > limit {
			scale = max(int(math.Floor(percentBase*(limit-top)/float64(len(lines)*style.Hook.Size))), 1)
		}

		block.sel = selectionAt(words, lines, style, scale, top)
	}

	if shown > 0 {
		block.subtitles = max(int(math.Ceil(block.bottom(style)))+style.Hook.Gap, style.Layout.MarginTop)
	}

	return block
}

// explicitHookBlock is the place of the hook with its lines; nil without them.
func explicitHookBlock(h *ExplicitHook, subs []ExplicitSubtitle, style *Style) *textBlock {
	if h == nil || h.End <= h.Start {
		return nil
	}

	words, lines := hookLineWords(h.Lines)
	if len(words) == 0 {
		return nil
	}

	width := words
	if h.Typewriter && !h.Select {
		// The lines of the typewriter hold two cursors each: the scale fits them too.
		width = cursorWords(words, lines)
	}

	block := blockOf(width, lines, ExplicitSpan{Start: h.Start, End: h.End}, subs, style)
	block.words = words

	return block
}

// topicBlock is the place of the topic title: its lines as the hook's.
func topicBlock(t ExplicitTitle, subs []ExplicitSubtitle, style *Style) *textBlock {
	words, lines := hookLineWords(strings.Split(t.Text, "\n"))

	return blockOf(words, lines, ExplicitSpan{Start: t.Start, End: t.End}, subs, style)
}

// shadowStyle is the style the soft shadow of the hook is drawn in: the text dark and translucent, no key word in
// another colour, no shadow of its own.
func shadowStyle(style *Style) *Style {
	shadow := *style
	shadow.Hook.Color, shadow.Hook.Highlight = hookShadowColor, ""
	shadow.Hook.Shadow = Border{Color: hookShadowColor, Size: 0}

	return &shadow
}

// shadowTags turn the text of the hook into its soft shadow.
func shadowTags() string {
	return fmt.Sprintf(`\1c&H000000&\1a%s\bord0\shad0\blur%d`, assOverrideAlpha(hookShadowColor), hookShadowBlur)
}

// shifted is the selection moved down and right by the shadow's shift.
func (sel selection) shifted() selection {
	out := sel
	out.start = point{x: sel.start.x + hookShadowShift, y: sel.start.y + hookShadowShift}
	out.center = point{x: sel.center.x + hookShadowShift, y: sel.center.y + hookShadowShift}

	return out
}

// stillEvents is a hook or a topic still at the place of the block from start to end, fading in and out over fade
// ms: its soft shadow, then its text; libass never wraps its lines (\q2, W2.3).
func stillEvents(block *textBlock, start, end float64, fade int, style *Style) string {
	textOf := func(h *HookStyle) string {
		var text strings.Builder

		for i, line := range block.lines {
			if i > 0 {
				text.WriteString(assLineBreak)
			}

			writeHookWords(&text, block.words, line, [2]int{}, h)
		}

		return text.String()
	}

	fade = min(fade, int((end-start)*millisPerSecond)/2)
	event := func(sel selection, extra, text string) string {
		return fmt.Sprintf("Dialogue: %d,%s,%s,%s,,0,0,0,,{\\an5%s%s%s\\q2%s}%s\n", hookLayer, formatTime(start),
			formatTime(end), hookStyleName, placeTags(sel.center, sel.center, 0), scaleTags(float64(sel.scale)),
			fadTag(fade, fade), extra, text)
	}

	return event(block.sel.shifted(), shadowTags(), textOf(&shadowStyle(style).Hook)) +
		event(block.sel, "", textOf(&style.Hook))
}

// topicEvents is the topic title still at its place, as large as the hook, with its shadow.
func topicEvents(t ExplicitTitle, block *textBlock, style *Style) string {
	if t.End <= t.Start {
		return ""
	}

	return stillEvents(block, t.Start, t.End, style.Section.Fade, style)
}
