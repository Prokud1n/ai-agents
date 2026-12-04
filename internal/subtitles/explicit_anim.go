package subtitles

import (
	"fmt"
	"math"
	"strings"
	"unicode"
)

// The animations of the explicit texts (reel render, W1.5): the words of a subtitle revealed as they are said, the
// hook typed letter by letter and the speed lines over its start. They are mechanics of the render: the texts and their
// times come from the decision as they are.

// The reveal of the words (subtitle_reveal words): the whole line is shown at once, translucent, and every word
// becomes opaque when its sound starts.
const (
	// revealAlpha: a word not said yet is this transparent (0x73 of 0xFF: about 45 %, seen at about 55 %). W2.2: 65 %
	// of W1.5 left the words almost unseen on a light wall.
	revealAlpha = 0x73
	// revealFade: a word becomes opaque over this, ms.
	revealFade = 80
)

// revealLines are the lines of the subtitle (squeezed as explicitLines does) with every word that has a letter or a
// digit (revealWord) translucent until its moment in Reveal (by the order of such words; past the moments — the
// last one) and opaque over revealFade from it; a word said before the subtitle starts (it was shifted under the hook)
// is opaque at once. A word of punctuation alone («—») takes the look of the word before it (the overrides go on);
// the spaces are kept as written.
func revealLines(sub *ExplicitSubtitle, style *Style) string {
	shown := `\1a` + assOverrideAlpha(style.Text.Color) + `\4a` + assOverrideAlpha(style.Shadow.Color)
	faint := `\1a` + fadedAlpha(style.Text.Color, revealAlpha) + `\4a` + fadedAlpha(style.Shadow.Color, revealAlpha)
	word := 0

	return writeLines(sub.Text, style.lineChars(), func(line string) string {
		// Split by single spaces: repeated spaces stay as written (explicitLines keeps them too).
		fields := strings.Split(line, " ")
		out := make([]string, 0, len(fields))

		for _, f := range fields {
			if !revealWord(f) || len(sub.Reveal) == 0 {
				out = append(out, escapeText(f))

				continue
			}

			tags := shown
			at := sub.Reveal[min(word, len(sub.Reveal)-1)]
			word++

			if ms := int(math.Round((at - sub.Start) * millisPerSecond)); ms >= 0 {
				tags = faint + fmt.Sprintf(`\t(%d,%d,%s)`, ms, ms+revealFade, shown)
			}

			out = append(out, "{"+tags+"}"+escapeText(f))
		}

		return strings.Join(out, " ")
	})
}

// revealWord: the word of a subtitle has a letter or a digit (it is said), not punctuation alone.
func revealWord(word string) bool {
	return strings.ContainsFunc(word, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// RevealWords are the words of a subtitle text that get a moment of their own in ExplicitSubtitle.Reveal.
func RevealWords(text string) []string {
	var out []string

	// The words as revealLines splits them: by the lines, then by single spaces.
	for _, line := range strings.Split(text, "\n") {
		for _, f := range strings.Split(line, " ") {
			if revealWord(f) {
				out = append(out, f)
			}
		}
	}

	return out
}

// fadedAlpha is the \1a value of the color made alpha more transparent (the opacities multiply).
func fadedAlpha(color string, alpha uint64) string {
	return fmt.Sprintf("&H%02X&", opaque-opacity(color)*(opaque-alpha)/opaque)
}

// The typewriter hook (opening.hook.animation typewriter): the letters of the hook appear one by one with the cursor
// «|» after the last one typed, the whole text typed in min(typewriterTyping, typewriterShare of the hook); then the
// cursor blinks until the hook goes (it fades out with it).
const (
	typewriterTyping = 1.2 // s
	typewriterShare  = 0.6
	// typewriterBlink: the cursor is shown and hidden for this long each, s.
	typewriterBlink  = 0.4
	typewriterCursor = "|"
)

// typewriterStep is an event of the typewriter: typed letters shown (over all lines), the cursor shown or not, from
// start to end, centiseconds of the reel.
type typewriterStep struct {
	start, end int
	typed      int
	cursor     bool
}

// typewriterSteps are the events of a hook of total letters from start to end, seconds: a step a letter (0..total
// typed) over the typing, then the blinking cursor; a blink step after which less than fade (s) of the hook would be
// left lasts to its end (the last step holds the whole fade out). Steps are on the centisecond grid of ASS; one that
// rounds to nothing is dropped.
func typewriterSteps(start, end float64, total int, fade float64) []typewriterStep {
	typing := min(typewriterTyping, typewriterShare*(end-start))
	cs := func(t float64) int { return int(math.Round(t * centisecondsPerSecond)) }

	var steps []typewriterStep

	add := func(from, to float64, typed int, cursor bool) {
		if a, b := cs(from), cs(min(to, end)); b > a {
			steps = append(steps, typewriterStep{start: a, end: b, typed: typed, cursor: cursor})
		}
	}

	for k := range total {
		add(start+typing*float64(k)/float64(total), start+typing*float64(k+1)/float64(total), k, true)
	}

	cursor := true
	for t := start + typing; t < end; t += typewriterBlink {
		next := t + typewriterBlink
		if end-next < fade {
			next = end
		}

		add(t, next, total, cursor)
		cursor = !cursor

		if next >= end {
			break
		}
	}

	return steps
}

// typewriterEvents are the hook typed letter by letter at the place and scale of the selection (selectionOf of the
// lines with their cursors: cursorWords). Every line always holds all its letters and two cursors — a hidden one
// before it (it keeps the line centered) and one after the typed letters (shown on the line typed last while the
// cursor is on) — so a letter never moves as the rest is typed: the letters not typed yet are there, transparent
// (\alpha&HFF&); libass never wraps them (\q2).
func typewriterEvents(h *ExplicitHook, words []string, lines [][2]int, sel *selection, style *Style) string {
	return typewriterEventsWith(h, words, lines, sel, style, "")
}

// typewriterEventsWith are typewriterEvents with the look added to the tags of every event (the soft shadow).
func typewriterEventsWith(
	h *ExplicitHook,
	words []string,
	lines [][2]int,
	sel *selection,
	style *Style,
	look string,
) string {
	runes := make([][]rune, 0, len(lines))
	total := 0

	for _, line := range lines {
		r := []rune(strings.Join(words[line[0]:line[1]], " "))
		runes = append(runes, r)
		total += len(r)
	}

	head := `{\an5\q2` + placeTags(sel.center, sel.center, 0) + scaleTags(float64(sel.scale)) + look
	fade := min(style.Hook.Fade, int((h.End-h.Start)*millisPerSecond)/2)
	steps := typewriterSteps(h.Start, h.End, total, float64(fade)/millisPerSecond)

	var b strings.Builder

	for i, s := range steps {
		fadeOut := 0
		if i == len(steps)-1 {
			fadeOut = min(fade, (s.end-s.start)*millisPerSecond/centisecondsPerSecond)
		}

		fmt.Fprintf(&b, "Dialogue: %d,%s,%s,%s,,0,0,0,,%s%s}%s\n", hookLayer,
			formatTime(float64(s.start)/centisecondsPerSecond), formatTime(float64(s.end)/centisecondsPerSecond),
			hookStyleName, head, fadTag(0, fadeOut), typedText(runes, s, style))
	}

	return b.String()
}

// cursorWords are the words of the hook with the two cursors of every line (one before its first word, one after its
// last): the width the typewriter lines take.
func cursorWords(words []string, lines [][2]int) []string {
	out := append([]string{}, words...)

	for _, line := range lines {
		out[line[0]] = typewriterCursor + out[line[0]]
		out[line[1]-1] += typewriterCursor
	}

	return out
}

// typedText is the text of the hook at a step: per line the hidden cursor, the typed letters, the cursor (shown on
// the line of the last typed letter — the first line before any — while the step shows it) and the rest hidden.
func typedText(lines [][]rune, s typewriterStep, style *Style) string {
	shown := `{\1a` + assOverrideAlpha(style.Hook.Color) + `\3a` + assOverrideAlpha(style.Outline.Color) + `\4a` +
		assOverrideAlpha(style.Hook.Shadow.Color) + `}`
	hidden := `{\alpha&HFF&}`
	current, start := 0, 0

	// The line of the last typed letter: the last line that starts before it.
	for i, line := range lines {
		if s.typed > start {
			current = i
		}

		start += len(line)
	}

	var b strings.Builder

	before := 0

	for i, line := range lines {
		if i > 0 {
			b.WriteString(assLineBreak)
		}

		typed := min(max(s.typed-before, 0), len(line))
		before += len(line)

		b.WriteString(hidden + typewriterCursor + shown + escapeText(string(line[:typed])))

		if s.cursor && i == current {
			b.WriteString(typewriterCursor + hidden)
		} else {
			b.WriteString(hidden + typewriterCursor)
		}

		b.WriteString(escapeText(string(line[typed:])))
	}

	return b.String()
}
