package subtitles

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// revealTransition finds the \t of a revealed word: its start and end, ms of the event.
var revealTransition = regexp.MustCompile(`\\t\((\d+),(\d+),`)

func TestRevealLines(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()

	tests := []struct {
		name string
		sub  ExplicitSubtitle
		// starts are the \t starts of the words in order, ms of the subtitle; opaque — words opaque at once.
		starts []int
		opaque int
		lines  int
	}{
		{
			name: "every word at its sound", sub: ExplicitSubtitle{Text: "раз два\nтри", Start: 1, End: 3,
				Reveal: []float64{1, 1.42, 2.05}},
			starts: []int{0, 420, 1050}, lines: 2,
		},
		{
			name: "a dash takes the look of the word before it", sub: ExplicitSubtitle{Text: "раз — два", Start: 1,
				End: 2, Reveal: []float64{1.1, 1.5}},
			starts: []int{100, 500}, lines: 1,
		},
		{
			name:   "words said before a subtitle shifted under the hook are opaque at once",
			sub:    ExplicitSubtitle{Text: "раз два три", Start: 4, End: 5, Reveal: []float64{3.5, 3.8, 4.2}},
			starts: []int{200}, opaque: 2, lines: 1,
		},
		{
			name: "repeated spaces kept", sub: ExplicitSubtitle{Text: "раз  два", Start: 0, End: 1,
				Reveal: []float64{0, 0.5}},
			starts: []int{0, 500}, lines: 1,
		},
		{
			name: "fewer moments than words: the last one", sub: ExplicitSubtitle{Text: "раз два три", Start: 0,
				End: 1, Reveal: []float64{0.1}},
			starts: []int{100, 100, 100}, lines: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			text := revealLines(&tt.sub, &style)

			var starts []int

			for _, m := range revealTransition.FindAllStringSubmatch(text, -1) {
				start, err := strconv.Atoi(m[1])
				require.NoError(t, err)

				end, err := strconv.Atoi(m[2])
				require.NoError(t, err)

				assert.Equal(t, revealFade, end-start)

				starts = append(starts, start)
			}

			assert.Equal(t, tt.starts, starts)
			// Translucent words: 45 % of the fill and of the shadow (40 % of black: 0x99 → 0xC7), seen at about 55 %.
			assert.Len(t, tt.starts, strings.Count(text, `\1a&H73&\4a&HC7&\t(`))
			assert.Equal(t, tt.opaque, strings.Count(text, `{\1a&H00&\4a&H99&}`))
			assert.Equal(t, tt.lines-1, strings.Count(text, assLineBreak), "the lines as they are")
			assert.Equal(t, strings.ReplaceAll(tt.sub.Text, "\n", ""), plainText(text), "no word added or lost")
		})
	}
}

// overrides are the ASS override blocks.
var overrides = regexp.MustCompile(`\{[^}]*\}`)

// plainText is the text of an event without its overrides and line breaks.
func plainText(text string) string {
	return strings.ReplaceAll(overrides.ReplaceAllString(text, ""), assLineBreak, "")
}

func TestRevealWords(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"ну,", "10", "к*ц!"}, RevealWords("ну, — 10\nк*ц! ..."))
	assert.Empty(t, RevealWords(" — "))
}

func TestExplicitRevealDocument(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	data := &ExplicitData{Duration: 5, FadeEvery: true, Subtitles: []ExplicitSubtitle{
		{Text: "раз два", Start: 1, End: 2, Reveal: []float64{1, 1.5}},
		{Text: "три", Start: 2, End: 3},
	}}

	doc := ExplicitDocument(data, &style)

	assert.Contains(t, doc, "0:00:01.00,0:00:02.00,Main,,0,0,0,,{\\q2\\fad(200,0)}{\\1a&H73&\\4a&HC7&\\t(0,80,")
	assert.Contains(t, doc, "\\t(500,580,\\1a&H00&\\4a&H99&)}два\n")
	assert.Contains(t, doc, "{\\q2\\fad(200,0)}три\n", "without moments the line is as before")
}

func TestTypewriterSteps(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		start, end float64
		letters    int
		// typing is when the last letter is typed, s; blinks — the steps of the blinking cursor after it.
		typing float64
		blinks int
	}{
		{name: "a long hook: typed in 1.2 s", start: 3, end: 6, letters: 12, typing: 4.2, blinks: 5},
		{name: "a short hook: in 60 % of it", start: 0, end: 2, letters: 8, typing: 1.2, blinks: 2},
		// The blink from 2.0 would leave 0.1 s: it lasts to the end.
		{name: "more letters than centiseconds", start: 0, end: 2.5, letters: 150, typing: 1.2, blinks: 3},
		// A blink of 2 cs at the end joins the one before it.
		{name: "a short last blink", start: 0, end: 2.02, letters: 8, typing: 1.2, blinks: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			steps := typewriterSteps(tt.start, tt.end, tt.letters, typewriterTestFade)
			require.NotEmpty(t, steps)

			last := steps[len(steps)-1]
			assert.GreaterOrEqual(t, last.end-last.start, centiseconds(typewriterTestFade), "the last step holds the fade")

			assert.Equal(t, centiseconds(tt.start), steps[0].start, "the first step at the start of the hook")
			assert.Equal(t, 0, steps[0].typed)
			assert.Equal(t, centiseconds(tt.end), steps[len(steps)-1].end, "the last one ends with the hook")

			typing, blinks, cursors := 0, 0, 0

			for i, s := range steps {
				assert.Greater(t, s.end, s.start, "step %d", i)

				if i > 0 {
					assert.Equal(t, steps[i-1].end, s.start, "steps follow each other")
					assert.GreaterOrEqual(t, s.typed, steps[i-1].typed, "letters are never untyped")
				}

				if s.typed < tt.letters {
					typing++
					assert.True(t, s.cursor, "the cursor is on while typing")

					continue
				}

				if blinks == 0 {
					assert.Equal(t, centiseconds(tt.typing), s.start, "all typed by min(1.2 s, 60 %)")
				}

				blinks++

				if s.cursor {
					cursors++
				}
			}

			assert.LessOrEqual(t, typing, tt.letters, "a step a letter at most")
			assert.Equal(t, tt.blinks, blinks)
			assert.Equal(t, (tt.blinks+1)/2, cursors, "the cursor blinks")

			if tt.letters < int(tt.typing*centisecondsPerSecond) {
				assert.Equal(t, tt.letters, typing, "every letter is a step")
			}
		})
	}
}

// typewriterTestFade is the fade out of the hook of the tests, s.
const typewriterTestFade = 0.15

// TestTypewriterWidth: the lines of the typewriter with their two cursors fit between the hook's side margins — the
// scale is fitted to them (a hook of 3 × 28 characters), and the document draws the hook at that scale.
func TestTypewriterWidth(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	hook := &ExplicitHook{
		Lines: []string{"АБВГДЕЖЗИКЛМНОПРСТУФХЦЧШЩЭЮЯ", "ЯЮЭЩШЧЦХФУТСРПОНМЛКИЗЖЕДГВБА", "ШИРОКАЯ СТРОКА ИЗ ДВАДЦАТИ В"},
		Start: 0, End: 3, Typewriter: true,
	}
	words, lines := hookLineWords(hook.Lines)
	withCursors := cursorWords(words, lines)
	sel := selectionOf(withCursors, lines, &style)

	width := linesWidth(withCursors, lines, &style) * float64(sel.scale) / percentBase
	assert.LessOrEqual(t, width, float64(FrameWidth-2*style.hookMarginSide()))
	assert.Greater(t, linesWidth(withCursors, lines, &style), linesWidth(words, lines, &style), "the cursors count")

	doc := ExplicitDocument(&ExplicitData{Duration: 5, Hook: hook}, &style)
	assert.Contains(t, doc, scaleTags(float64(sel.scale))+"}", "the scale of the lines with the cursors")
}

func TestTypedText(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	lines := [][]rune{[]rune("АБ В"), []rune("ГД")}
	full := "АБ ВГД"

	tests := []struct {
		name   string
		step   typewriterStep
		shown  string
		cursor int // the line with the cursor shown; -1 — none
	}{
		{name: "the cursor off before any", step: typewriterStep{}, shown: "", cursor: -1},
		{name: "nothing typed: the cursor at the start", step: typewriterStep{cursor: true}, shown: "", cursor: 0},
		{name: "in the first line", step: typewriterStep{typed: 3, cursor: true}, shown: "АБ ", cursor: 0},
		{name: "the first line typed", step: typewriterStep{typed: 4, cursor: true}, shown: "АБ В", cursor: 0},
		{name: "in the second line", step: typewriterStep{typed: 5, cursor: true}, shown: "АБ ВГ", cursor: 1},
		{name: "all typed, the cursor off", step: typewriterStep{typed: 6}, shown: full, cursor: -1},
	}

	hidden := `{\alpha&HFF&}`

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			text := typedText(lines, tt.step, &style)

			// Every line holds all its letters and two cursors: the letters never move as they are typed.
			out := strings.Split(text, assLineBreak)
			require.Len(t, out, len(lines))

			for i, line := range out {
				assert.Equal(t, 2, strings.Count(plainText(line), typewriterCursor), "line %d", i)
				assert.Equal(t, string(lines[i]), strings.ReplaceAll(plainText(line), typewriterCursor, ""))
			}

			// What is shown: the text between the visible look and the hidden one.
			shown, cursor := visible(out, hidden)
			assert.Equal(t, tt.shown, shown)
			assert.Equal(t, tt.cursor, cursor)
		})
	}
}

// visible is the shown letters of the lines of a typed hook (without the cursor) and the line whose cursor is shown:
// the text after an override block that is not the hidden look.
func visible(lines []string, hidden string) (text string, cursor int) {
	var shown strings.Builder

	cursor = -1

	for i, line := range lines {
		on := true
		rest := line

		for rest != "" {
			if strings.HasPrefix(rest, "{") {
				end := strings.Index(rest, "}")
				on = rest[:end+1] != hidden
				rest = rest[end+1:]

				continue
			}

			next := strings.Index(rest, "{")
			if next < 0 {
				next = len(rest)
			}

			if on {
				run := rest[:next]
				if strings.Contains(run, typewriterCursor) {
					cursor = i
				}

				shown.WriteString(strings.ReplaceAll(run, typewriterCursor, ""))
			}

			rest = rest[next:]
		}
	}

	return shown.String(), cursor
}

func TestExplicitTypewriterHook(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	data := &ExplicitData{Duration: 10, Hook: &ExplicitHook{
		Lines: []string{"ПЕЧАТЬ {ХУКА}", "ДВЕ"}, Start: 2, End: 4.5, Typewriter: true,
	}}

	doc := ExplicitDocument(data, &style)
	events := hookEvents(doc)

	letters := len([]rune("ПЕЧАТЬ {ХУКА}ДВЕ"))
	// A step a letter, all typed in 1.2 s, then the cursor blinks (1.3 s: 3 steps, the last one 0.5 s).
	require.Len(t, events, letters+3)
	assert.True(t, strings.HasPrefix(events[0], "Dialogue: 2,0:00:02.00,"))
	assert.Contains(t, events[letters], ",0:00:03.20,", "typed by 2 + 1.2 s")
	assert.True(t, strings.HasSuffix(strings.Split(events[len(events)-1], ",")[2], "0:00:04.50"))
	assert.Contains(t, events[len(events)-1], `\fad(0,150)`, "the hook fades out with the cursor")

	for _, e := range events {
		assert.Contains(t, e, `{\an5\q2\pos(`, "libass never wraps the typed lines")
	}
	assert.Contains(t, events[1], `{\alpha&HFF&}`, "the letters not typed are transparent")
	assert.Contains(t, doc, `\{ХУКА\}`, "escaped")
	assert.NotContains(t, doc, `{ХУКА}`)
	assert.NotContains(t, doc, `\p1`, "no speed lines without speed_lines")
}

// hookEvents are the events of the Hook style on its layer, in order, without the soft shadow of the text (its
// blurred copy, W2.2).
func hookEvents(doc string) []string {
	var out []string

	for line := range strings.SplitSeq(doc, "\n") {
		if strings.HasPrefix(line, "Dialogue: 2,") && strings.Contains(line, ","+hookStyleName+",") &&
			!strings.Contains(line, `\blur`) {
			out = append(out, line)
		}
	}

	return out
}

func TestRevealVisibility(t *testing.T) {
	t.Parallel()

	// W2.2: a word not said yet is seen at about 55 % (W1.5: 35 %, almost unseen on a light wall).
	assert.InDelta(t, 0.55, float64(opaque-revealAlpha)/opaque, 0.01)
}
