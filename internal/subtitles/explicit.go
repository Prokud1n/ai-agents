package subtitles

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// Explicit texts (reel render, W1.2): the editor agent decides every line of the reel and the words it shows, the
// times come from the words. The document takes them as they are: no orthography, censoring, grouping into phrases or
// hiding — none of the heuristics of buildDocument. The look and the places are the trainer's style (DefaultStyle).

// explicitJoin: a subtitle that starts within this of the end of the one before it follows it without a fade.
const explicitJoin = 0.02

// noWrap: libass never wraps the line (\q2).
const noWrap = `\q2`

// overlapEpsilon absorbs the float noise of the times of the reel compared with ExplicitData.MinOverlap, seconds.
const overlapEpsilon = 1e-9

// ExplicitData is a reel whose every text and its time are decided (BurnExplicit). Times are seconds of the reel.
type ExplicitData struct {
	VideoPath  string
	OutputPath string // MP4, H.264 + AAC, 1080×1920
	// Cut renders only its fragments of the video, in the same pass (with ffmpeg.Cut.Framing of the reel).
	Cut     *ffmpeg.Cut
	ToneMap bool
	// Duration of the reel: the top line is shown over all of it.
	Duration float64
	// Subtitles are the white lines; "\n" breaks a line.
	Subtitles []ExplicitSubtitle
	// FadeEvery: every subtitle fades in (layout.fade_in); false — only one after a gap, as the phrase layout does.
	FadeEvery bool
	// Titles are the peach headings, at most one at a time.
	Titles []ExplicitTitle
	// Hook is the hook title; nil — none.
	Hook *ExplicitHook
	// TopbarLeft and TopbarRight are the texts of the top line (editjob.CheckTopbar); empty — nothing on that side.
	TopbarLeft  string
	TopbarRight string
	// Camera is the time of the interface of a camera over the picture (the teaser, cameraEvents); nil — none.
	Camera *ExplicitSpan
	// MinOverlap: a subtitle shown with the hook or a topic title less than this (seconds) is not under it (W2.3): it
	// stands at its own place, and the hook or the topic makes no room for it; 0 — any overlap.
	MinOverlap float64
}

// ExplicitSpan is a time of the reel, seconds.
type ExplicitSpan struct {
	Start float64
	End   float64
}

// ExplicitSubtitle is a white subtitle line shown from Start to End.
type ExplicitSubtitle struct {
	Text  string
	Start float64
	End   float64
	// Reveal are the moments its words become opaque (RevealWords: the words of Text with a letter or a digit, in
	// order), seconds of the reel; nil — the line is opaque at once.
	Reveal []float64
}

// ExplicitTitle is a heading (the Section style) shown from Start to End above the place of the subtitles, or below
// it with Below; "\n" breaks a line. A Topic is drawn as the hook (its font, size and soft shadow, still, fading in and
// out) at its place, the subtitles shown with it under its lines (W2.2).
type ExplicitTitle struct {
	Text  string
	Start float64
	End   float64
	Below bool
	Topic bool
}

// ExplicitHook is the hook title of the Lines (the hook's style, the lines as they are) from Start to End: with
// Select it appears by the select animation, with Typewriter it is typed letter by letter (typewriterEvents),
// otherwise it fades in and out at its place. SpeedLines draws the speed lines over the frame at its start
// (speedLineEvents). No Lines: nothing is drawn, the subtitles keep their place. The subtitles shown with the lines
// stand under them (explicitHookBlock).
type ExplicitHook struct {
	Lines      []string
	Start      float64
	End        float64
	Select     bool
	Typewriter bool
	SpeedLines bool
}

// BurnExplicit renders the explicit texts onto the cut of the video with libass, in the trainer's style.
func (s *Service) BurnExplicit(ctx context.Context, data *ExplicitData) (*BurnResult, error) {
	if data.VideoPath == "" || data.OutputPath == "" {
		return nil, fmt.Errorf("failed to burn subtitles: %w", ErrEmptyPath)
	}

	style := ExplicitStyle()

	report, err := s.burn(ctx, &burnJob{
		ass: ExplicitDocument(data, &style), video: data.VideoPath, output: data.OutputPath, shade: shade(&style),
		cut: data.Cut, toneMap: data.ToneMap,
	})
	if err != nil {
		return nil, err
	}

	cues := len(data.Subtitles)
	result := &BurnResult{
		Cues: cues, FontFallbacks: fontFallbacks(&style, report.Fonts, cues > 0), MissingGlyphs: report.MissingGlyphs,
		Fonts: report.Fonts, Sound: report.Sound,
	}
	s.logResult(ctx, result)

	return result, nil
}

// ExplicitDocument is the ASS document of the explicit texts in the style: the subtitles, the headings, the hook and
// the top line.
func ExplicitDocument(data *ExplicitData, style *Style) string {
	var b strings.Builder

	places := make([]titlePlace, 0, len(data.Titles))
	for _, t := range data.Titles {
		subs := data.Subtitles
		if t.Topic {
			subs = data.subtitlesWith(ExplicitSpan{Start: t.Start, End: t.End})
		}

		places = append(places, titlePlaceOf(t, subs, style))
	}

	var hook *textBlock
	if data.Hook != nil {
		hook = explicitHookBlock(data.Hook, data.subtitlesWith(ExplicitSpan{Start: data.Hook.Start, End: data.Hook.End}),
			style)
	}

	writeHeader(&b, style, false)
	writeExplicitSubtitles(&b, data, places, hook, style)
	b.WriteString(explicitTitleEvents(data.Titles, places, style))

	if hook != nil {
		b.WriteString(explicitHookEvents(data.Hook, hook, style))
	}

	if data.Camera != nil {
		b.WriteString(cameraEvents(*data.Camera, style))
	}

	branding := &Branding{TopbarLeft: data.TopbarLeft, TopbarRight: data.TopbarRight}
	b.WriteString(topbarEvents(branding, data.Duration, 0, style))

	return b.String()
}

// writeExplicitSubtitles writes the subtitles in the Main style at its place (lower under a heading above them that
// takes their place: titlePlace.subtitles, and under the hook shown with them: textBlock.subtitles): the lines as they
// are (escaped, never wrapped: \q2), a line longer than layout.max_line_chars squeezed, a fade in after a gap (or
// every one with FadeEvery).
func writeExplicitSubtitles(
	b *strings.Builder,
	data *ExplicitData,
	places []titlePlace,
	hook *textBlock,
	style *Style,
) {
	prevEnd := math.Inf(-1)

	for _, sub := range data.Subtitles {
		if sub.End <= sub.Start {
			continue
		}

		fade := 0
		if data.FadeEvery || sub.Start-prevEnd > explicitJoin {
			fade = min(style.Layout.FadeIn, int((sub.End-sub.Start)*millisPerSecond)/2)
		}

		margin := 0

		for i, t := range data.Titles {
			least := 0.0
			if t.Topic {
				least = data.MinOverlap
			}

			if shownWith(sub, ExplicitSpan{Start: t.Start, End: t.End}, least) {
				margin = max(margin, places[i].subtitles)
			}
		}

		if hook != nil && shownWith(sub, ExplicitSpan{Start: data.Hook.Start, End: data.Hook.End}, data.MinOverlap) {
			margin = max(margin, hook.subtitles)
		}

		text := explicitLines(sub.Text, style.lineChars())
		if sub.Reveal != nil {
			text = revealLines(&sub, style)
		}

		writeDialogue(b, sub.Start, sub.End, margin, `{\q2`+fadTag(fade, 0)+"}"+text)
		prevEnd = sub.End
	}
}

// subtitlesWith are the subtitles shown with the hook or a topic title of the span: at least MinOverlap of it.
func (d *ExplicitData) subtitlesWith(span ExplicitSpan) []ExplicitSubtitle {
	out := make([]ExplicitSubtitle, 0, len(d.Subtitles))

	for _, s := range d.Subtitles {
		if shownWith(s, span, d.MinOverlap) {
			out = append(out, s)
		}
	}

	return out
}

// shownWith: the subtitle is shown with the text of the span, at least least seconds of it (any time with 0).
func shownWith(s ExplicitSubtitle, span ExplicitSpan, least float64) bool {
	overlap := min(s.End, span.End) - max(s.Start, span.Start)

	return overlap > 0 && overlap >= least-overlapEpsilon
}

// explicitLines are the lines of a text joined by \N, escaped, each longer than maxChars squeezed (\fscx).
func explicitLines(text string, maxChars int) string {
	return writeLines(text, maxChars, escapeText)
}

// writeLines are the lines of a text joined by \N, each written by write, each longer than maxChars squeezed (\fscx).
func writeLines(text string, maxChars int, write func(line string) string) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	prevScale := fullScaleX

	for _, line := range lines {
		prefix := ""
		if scale := charsScale(utf8.RuneCountInString(line), maxChars); scale != prevScale {
			prefix = fmt.Sprintf(`{\fscx%d}`, scale)
			prevScale = scale
		}

		out = append(out, prefix+write(line))
	}

	return strings.Join(out, assLineBreak)
}

// titlePlace is where a heading stands: its top, px, and the margin of the subtitles shown with it (0: the style's);
// topic — the place of a topic title (topicBlock).
type titlePlace struct {
	top, subtitles int
	topic          *textBlock
}

// titlePlaceOf places a heading clear of the top line and the subtitles. Above them its bottom is where the style's
// one-line heading ends (section.margin + size), its lines going up, but its top not over the top line (its band
// and hook.gap): a heading too tall for the room pushes the subtitles shown with it down, the gap of the style kept
// between them. Below them its top is hook.gap under the subtitles shown with it (their lines as they are, one
// without any).
func titlePlaceOf(t ExplicitTitle, subs []ExplicitSubtitle, style *Style) titlePlace {
	if t.Topic {
		block := topicBlock(t, subs, style)

		return titlePlace{top: int(block.sel.center.y - blockHeight(len(block.lines), block.sel.scale, style)/2),
			subtitles: block.subtitles, topic: block}
	}

	c, l := &style.Section, &style.Layout
	height := titleHeight(lineCount(t.Text), c.Size)

	if t.Below {
		shown := 1

		for _, s := range subs {
			if s.Start < t.End && t.Start < s.End {
				shown = max(shown, lineCount(s.Text))
			}
		}

		return titlePlace{top: l.MarginTop + int(float64(shown*style.Text.Size)*lineHeightFactor) + style.Hook.Gap}
	}

	bottom := c.Margin + c.Size
	place := titlePlace{top: max(bottom-height, topbarBottom(style)+style.Hook.Gap)}

	if gap := max(l.MarginTop-bottom, 0); place.top+height+gap > l.MarginTop {
		place.subtitles = place.top + height + gap
	}

	return place
}

// titleHeight is the height of a heading of the lines, px: the first as tall as the font size, the next ones a line
// spacing each.
func titleHeight(lines, size int) int {
	return size + int(float64((lines-1)*size)*lineHeightFactor)
}

// lineCount is the number of lines of a text ("\n" breaks a line).
func lineCount(text string) int {
	return strings.Count(text, "\n") + 1
}

// topbarBottom is the bottom of the band of the top line, px (the top safe zone without one).
func topbarBottom(style *Style) int {
	if !style.Topbar.Enabled {
		return SafeZoneTop
	}

	_, bottom := style.topbarSpan()

	return bottom
}

// explicitTitleEvents are the headings in the Section style at their places (titlePlaceOf), centered, fading in and
// out, never wrapped.
func explicitTitleEvents(titles []ExplicitTitle, places []titlePlace, style *Style) string {
	c := &style.Section

	var b strings.Builder

	for i, t := range titles {
		if t.End <= t.Start {
			continue
		}

		if places[i].topic != nil {
			b.WriteString(topicEvents(t, places[i].topic, style))

			continue
		}

		fade := min(c.Fade, int((t.End-t.Start)*millisPerSecond)/2)

		fmt.Fprintf(&b, "Dialogue: %d,%s,%s,%s,,0,0,0,,{\\an%d\\pos(%d,%d)\\q2%s}%s\n", hookLayer, formatTime(t.Start),
			formatTime(t.End), sectionStyleName, topAlignment, FrameWidth/2, places[i].top, fadTag(fade, fade),
			explicitLines(t.Text, style.sectionLineChars()))
	}

	return b.String()
}

// explicitHookEvents are the hook of the lines at the place of its block: the select animation, the typewriter, or the
// hook still at the place where the animation ends (its center and scale), fading in and out; each with its soft
// shadow under it (a dark blurred copy of the text, moved down and right); the speed lines under them.
func explicitHookEvents(h *ExplicitHook, block *textBlock, style *Style) string {
	speed := ""
	if h.SpeedLines {
		speed = speedLineEvents(h, &block.sel)
	}

	shadow, look := shadowStyle(style), shadowTags()
	sel, shifted := block.sel, block.sel.shifted()

	switch {
	case h.Select:
		tm := selectTimesFrom(h.Start, h.End, style)

		// libass never wraps the lines of the hook (\q2, W2.3): its scale is fitted to them.
		return speed + selectEventsAt(&selectHook{words: block.words, lines: block.lines, sel: shifted, tm: tm,
			look: noWrap + look}, shadow) + selectEventsAt(&selectHook{words: block.words, lines: block.lines, sel: sel,
			tm: tm, look: noWrap, frame: true}, style)
	case h.Typewriter:
		return speed + typewriterEventsWith(h, block.words, block.lines, &shifted, shadow, look) +
			typewriterEvents(h, block.words, block.lines, &sel, style)
	}

	return speed + stillEvents(block, h.Start, h.End, style.Hook.Fade, style)
}

// hookLineWords are the words of the lines and every line as [from, to) of them; empty lines are skipped.
func hookLineWords(lines []string) (words []string, ranges [][2]int) {
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		ranges = append(ranges, [2]int{len(words), len(words) + len(fields)})
		words = append(words, fields...)
	}

	return words, ranges
}
