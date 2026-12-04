package subtitles

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExplicitDocument(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	data := &ExplicitData{
		Duration: 12,
		Subtitles: []ExplicitSubtitle{
			{Text: "первая строка,\nвторая", Start: 1, End: 2.5},
			{Text: "сразу следом", Start: 2.5, End: 3.4},
			{Text: "очень-очень длинная строка субтитра без переноса", Start: 5, End: 6},
		},
		Titles: []ExplicitTitle{
			{Text: "РАЗДЕЛ 1", Start: 4, End: 7},
			{Text: "ПОД\nСТРОКОЙ", Start: 8, End: 9, Below: true},
		},
		Hook:       &ExplicitHook{Lines: []string{"ХУК В ДВЕ", "СТРОКИ"}, Start: 1.5, End: 4},
		TopbarLeft: "tg: test", TopbarRight: speedRight,
	}

	doc := ExplicitDocument(data, &style)

	for _, want := range []string{
		// The lines as they are, the first after a gap fades in, the next one right after it does not; both are shown
		// with the hook, at their times, under its two lines (W2.2).
		"Dialogue: 0,0:00:01.00,0:00:02.50,Main,,0,0,578,,{\\q2\\fad(200,0)}первая строка,\\Nвторая\n",
		"Dialogue: 0,0:00:02.50,0:00:03.40,Main,,0,0,578,,{\\q2}сразу следом\n",
		// A line longer than the style's is squeezed, not wrapped.
		"0:00:05.00,0:00:06.00,Main,,0,0,0,,{\\q2\\fad(200,0)}{\\fscx62}очень-очень длинная строка субтитра без переноса\n",
		// A heading of one line above the subtitles: where the style puts it; below, without subtitles: under one line.
		"Dialogue: 2,0:00:04.00,0:00:07.00,Section,,0,0,0,,{\\an8\\pos(540,372)\\q2\\fad(150,150)}РАЗДЕЛ 1\n",
		"Dialogue: 2,0:00:08.00,0:00:09.00,Section,,0,0,0,,{\\an8\\pos(540,554)\\q2\\fad(150,150)}ПОД\\NСТРОКОЙ\n",
		// The hook still (not the select animation), from its start, its lines as they are; its soft shadow first.
		"Dialogue: 2,0:00:01.50,0:00:04.00,Hook,,0,0,0,,{\\an5\\pos(",
		"\\1c&H000000&\\1a&H59&\\bord0\\shad0\\blur6}ХУК В ДВЕ\\NСТРОКИ\n",
		"}ХУК В ДВЕ\\NСТРОКИ\n",
		"Topbar,,0,0,0,,{\\an4\\pos(60,286)\\q2}tg: test\n",
		"0:00:00.00,0:00:12.00,Topbar",
	} {
		assert.Contains(t, doc, want)
	}

	assert.NotContains(t, doc, "Shade,,", "no drawings under the subtitles")
}

func TestExplicitDocumentSelectHook(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	data := &ExplicitData{
		Duration: 10,
		Hook:     &ExplicitHook{Lines: []string{"ХУК"}, Start: 2.5, End: 5, Select: true},
	}

	doc := ExplicitDocument(data, &style)

	// The animation from the start of the main part: the small hook stands still until 2.5 + 0.95 s.
	assert.Contains(t, doc, "Dialogue: 2,0:00:02.50,0:00:03.45,Hook,")
	assert.Contains(t, doc, "\\p1}m ", "the selection frame")
	assert.NotContains(t, doc, "0:00:00.00,0:00:00.95,Hook", "nothing of the hook before its start")
	assert.LessOrEqual(t, lastHookEnd(doc), "0:00:05.00")
}

// lastHookEnd is the latest end of the hook events.
func lastHookEnd(doc string) string {
	latest := ""

	for line := range strings.SplitSeq(doc, "\n") {
		fields := strings.Split(line, ",")
		if len(fields) > 3 && fields[3] == hookStyleName && fields[2] > latest {
			latest = fields[2]
		}
	}

	return latest
}

func TestExplicitPhraseFades(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	subs := []ExplicitSubtitle{{Text: wordOne, Start: 1, End: 2}, {Text: wordTwo, Start: 2, End: 3}}

	var every, gaps strings.Builder

	writeExplicitSubtitles(&every, &ExplicitData{Subtitles: subs, FadeEvery: true}, nil, nil, &style)
	writeExplicitSubtitles(&gaps, &ExplicitData{Subtitles: subs}, nil, nil, &style)

	assert.Equal(t, 2, strings.Count(every.String(), `\fad(`), "words: every line fades in")
	assert.Equal(t, 1, strings.Count(gaps.String(), `\fad(`), "phrase: only after a gap")
}

// TestExplicitTitlePlaces: headings of two lines stay clear of the top line (its band 250..322 and hook.gap 24) and of
// the subtitles shown with them (their top at margin_top 455, 75 px a line).
func TestExplicitTitlePlaces(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	data := &ExplicitData{
		Duration: 10,
		Subtitles: []ExplicitSubtitle{
			{Text: "под двухстрочным\nзаголовком", Start: 1, End: 2},
			{Text: "две строки\nсубтитра", Start: 5, End: 6},
			{Text: "одна строка", Start: 8, End: 9},
		},
		Titles: []ExplicitTitle{
			{Text: "ДВЕ СТРОКИ\nНАД", Start: 1, End: 2.5},
			{Text: "ДВЕ СТРОКИ\nПОД", Start: 5, End: 6, Below: true},
			{Text: "ПОД ОДНОЙ", Start: 8, End: 9, Below: true},
		},
	}

	doc := ExplicitDocument(data, &style)

	for _, want := range []string{
		// Above: 78 + 97 px tall, its top under the top line (322 + 24), not at 450 − 175 = 275 over it.
		"0:00:01.00,0:00:02.50,Section,,0,0,0,,{\\an8\\pos(540,346)\\q2",
		// The subtitle under it goes down: the heading ends at 346 + 175 = 521, the gap of the style (455 − 450) kept.
		"Dialogue: 0,0:00:01.00,0:00:02.00,Main,,0,0,526,,",
		// Below two lines of subtitles: 455 + 2 × 75 + 24; below one line: 455 + 75 + 24.
		"0:00:05.00,0:00:06.00,Section,,0,0,0,,{\\an8\\pos(540,629)\\q2",
		"0:00:08.00,0:00:09.00,Section,,0,0,0,,{\\an8\\pos(540,554)\\q2",
		// The subtitles shown with a heading below them stay where they are.
		"Dialogue: 0,0:00:05.00,0:00:06.00,Main,,0,0,0,,",
	} {
		assert.Contains(t, doc, want)
	}

	_, topbar := style.topbarSpan()
	for i, title := range data.Titles {
		place := titlePlaceOf(title, data.Subtitles, &style)
		height := titleHeight(lineCount(title.Text), style.Section.Size)

		assert.GreaterOrEqual(t, place.top, topbar, "title %d under the top line", i)

		subTop := style.Layout.MarginTop
		if place.subtitles > 0 {
			subTop = place.subtitles
		}

		if !title.Below {
			assert.LessOrEqual(t, place.top+height, subTop, "title %d over the subtitles", i)
		}
	}
}

// TestExplicitEscaping: a text never becomes ASS markup — braces are escaped, a backslash is dropped (no \N or \b1).
func TestExplicitEscaping(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	data := &ExplicitData{
		Duration:  5,
		Subtitles: []ExplicitSubtitle{{Text: `жирный {\b1} и \N буквально`, Start: 1, End: 2}},
		Titles:    []ExplicitTitle{{Text: `{\fs200}ЗАГОЛОВОК`, Start: 1, End: 2}},
		Hook:      &ExplicitHook{Lines: []string{`ХУК {\c&H0000FF&}`}, Start: 0, End: 1},
	}

	doc := ExplicitDocument(data, &style)

	assert.Contains(t, doc, `жирный \{b1\} и N буквально`)
	assert.Contains(t, doc, `\{fs200\}ЗАГОЛОВОК`)
	assert.Contains(t, doc, `ХУК \{c&H0000FF&\}`)
	assert.NotContains(t, doc, `{\b1}`)
	assert.NotContains(t, doc, `{\fs200}`)
}

func TestSelectFrameGone(t *testing.T) {
	t.Parallel()

	// 0.95 s still, 0.28 s growing, the cursor 0.44 s after: gone 1.67 s after the start, never past the end.
	assert.InDelta(t, 3.67, SelectFrameGone(2, 5), 1e-9)
	assert.InDelta(t, 3, SelectFrameGone(2, 3), 1e-9)
}
