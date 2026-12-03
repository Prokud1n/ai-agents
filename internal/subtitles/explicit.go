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
}

// ExplicitSubtitle is a white subtitle line shown from Start to End.
type ExplicitSubtitle struct {
	Text  string
	Start float64
	End   float64
}

// ExplicitTitle is a heading (the Section style) shown from Start to End above the place of the subtitles, or below
// it with Below; "\n" breaks a line.
type ExplicitTitle struct {
	Text  string
	Start float64
	End   float64
	Below bool
}

// ExplicitHook is the hook title of the Lines (the hook's style, the lines as they are) from Start to End: with
// Select it appears by the select animation, otherwise it fades in and out at its place.
type ExplicitHook struct {
	Lines  []string
	Start  float64
	End    float64
	Select bool
}

// BurnExplicit renders the explicit texts onto the cut of the video with libass, in the trainer's style.
func (s *Service) BurnExplicit(ctx context.Context, data *ExplicitData) (*BurnResult, error) {
	if data.VideoPath == "" || data.OutputPath == "" {
		return nil, fmt.Errorf("failed to burn subtitles: %w", ErrEmptyPath)
	}

	style := DefaultStyle()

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

	writeHeader(&b, style, false)
	writeExplicitSubtitles(&b, data.Subtitles, data.FadeEvery, style)
	b.WriteString(explicitTitleEvents(data.Titles, style))

	if data.Hook != nil {
		b.WriteString(explicitHookEvents(data.Hook, style))
	}

	branding := &Branding{TopbarLeft: data.TopbarLeft, TopbarRight: data.TopbarRight}
	b.WriteString(topbarEvents(branding, data.Duration, 0, style))

	return b.String()
}

// writeExplicitSubtitles writes the subtitles in the Main style at its place: the lines as they are (escaped), a line
// longer than layout.max_line_chars squeezed, a fade in after a gap (or every one with fadeEvery).
func writeExplicitSubtitles(b *strings.Builder, subs []ExplicitSubtitle, fadeEvery bool, style *Style) {
	prevEnd := math.Inf(-1)

	for _, sub := range subs {
		if sub.End <= sub.Start {
			continue
		}

		fade := 0
		if fadeEvery || sub.Start-prevEnd > explicitJoin {
			fade = min(style.Layout.FadeIn, int((sub.End-sub.Start)*millisPerSecond)/2)
		}

		writeDialogue(b, sub.Start, sub.End, 0, fadePrefix(fade)+explicitLines(sub.Text, style.lineChars()))
		prevEnd = sub.End
	}
}

// explicitLines are the lines of a text joined by \N, escaped, each longer than maxChars squeezed (\fscx).
func explicitLines(text string, maxChars int) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	prevScale := fullScaleX

	for _, line := range lines {
		prefix := ""
		if scale := charsScale(utf8.RuneCountInString(line), maxChars); scale != prevScale {
			prefix = fmt.Sprintf(`{\fscx%d}`, scale)
			prevScale = scale
		}

		out = append(out, prefix+escapeText(line))
	}

	return strings.Join(out, assLineBreak)
}

// explicitTitleEvents are the headings in the Section style: above the subtitles the bottom of the heading stands
// where the style's one-line heading ends (its lines go up), below them its top stands hook.gap under the place of
// the longest subtitle (layout.max_lines lines at layout.margin_top); centered, fading in and out.
func explicitTitleEvents(titles []ExplicitTitle, style *Style) string {
	c := &style.Section

	var b strings.Builder

	for _, t := range titles {
		if t.End <= t.Start {
			continue
		}

		place := fmt.Sprintf(`\an%d\pos(%d,%d)`, bottomAlignment, FrameWidth/2, c.Margin+c.Size)
		if t.Below {
			place = fmt.Sprintf(`\an%d\pos(%d,%d)`, topAlignment, FrameWidth/2, titleBelowTop(style))
		}

		fade := min(c.Fade, int((t.End-t.Start)*millisPerSecond)/2)

		fmt.Fprintf(&b, "Dialogue: %d,%s,%s,%s,,0,0,0,,{%s%s}%s\n", hookLayer, formatTime(t.Start), formatTime(t.End),
			sectionStyleName, place, fadTag(fade, fade), explicitLines(t.Text, style.sectionLineChars()))
	}

	return b.String()
}

// titleBelowTop is the top of a heading below the subtitles, px.
func titleBelowTop(style *Style) int {
	l := &style.Layout

	return l.MarginTop + int(float64(l.MaxLines*style.Text.Size)*lineHeightFactor) + style.Hook.Gap
}

// explicitHookEvents are the hook of the lines: the select animation, or the hook still at the place where the
// animation ends (its center and scale), fading in and out.
func explicitHookEvents(h *ExplicitHook, style *Style) string {
	words, lines := hookLineWords(h.Lines)
	if len(words) == 0 || h.End <= h.Start {
		return ""
	}

	if h.Select {
		return selectEventsOf(words, lines, selectTimesFrom(h.Start, h.End, style), style)
	}

	sel := selectionOf(words, lines, style)
	fade := min(style.Hook.Fade, int((h.End-h.Start)*millisPerSecond)/2)

	var text strings.Builder

	for i, line := range lines {
		if i > 0 {
			text.WriteString(assLineBreak)
		}

		writeHookWords(&text, words, line, [2]int{}, &style.Hook)
	}

	return fmt.Sprintf("Dialogue: %d,%s,%s,%s,,0,0,0,,{\\an5%s%s%s}%s\n", hookLayer, formatTime(h.Start),
		formatTime(h.End), hookStyleName, placeTags(sel.center, sel.center, 0), scaleTags(float64(sel.scale)),
		fadTag(fade, fade), text.String())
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
