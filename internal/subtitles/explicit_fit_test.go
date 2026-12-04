package subtitles

import (
	"io"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// A topic (or a hook) of two lines of 19 and 18 characters, as the trainer's (W2.3), and a line of 28 of the widest
// capitals.
const (
	fitLineOne  = "ТРИ ОШИБКИ В ПЛАНКЕ"
	fitLineTwo  = "КОТОРЫЕ ДЕЛАЮТ ВСЕ"
	fitWideLine = "ЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖ"
	fitTopic    = fitLineOne + "\n" + fitLineTwo
	// widthTolerance: libass draws a line of the hook within 3 % of its estimate (hookTextWidth).
	widthTolerance = 0.03
	// underText and pastText are the subtitles of the overlap tests: under the hook (or the topic) of 1–3 s for 1 s,
	// and started 0.03 s before it ends.
	underText = "под хуком"
	pastText  = "после хука"
)

// TestExplicitTwoLineTopic: a topic of two lines of 19 and 18 capitals keeps its two lines within 90 % of the width
// at about 80–85 % of the hook's size (the trainer's: about 82 %), and libass never wraps them (\q2).
func TestExplicitTwoLineTopic(t *testing.T) {
	t.Parallel()

	style := ExplicitStyle()
	title := ExplicitTitle{Text: fitTopic, Start: 3, End: 6, Topic: true}

	place := titlePlaceOf(title, nil, &style)
	require.NotNil(t, place.topic)
	require.Len(t, place.topic.lines, 2)

	scale := place.topic.sel.scale
	assert.GreaterOrEqual(t, scale, 80)
	assert.LessOrEqual(t, scale, 85)

	width := linesWidth(place.topic.words, place.topic.lines, &style) * float64(scale) / percentBase
	assert.LessOrEqual(t, width, 0.9*FrameWidth)
	assert.Greater(t, width, 0.85*FrameWidth, "the widest line fills the width")

	doc := ExplicitDocument(&ExplicitData{Duration: 8, Titles: []ExplicitTitle{title}}, &style)
	assertNoWrap(t, doc, 2)
}

// TestExplicitHookNoWrap: every event of the text of the hook — the select animation, the typewriter, still — and of
// its soft shadow tells libass not to wrap it (\q2).
func TestExplicitHookNoWrap(t *testing.T) {
	t.Parallel()

	style := ExplicitStyle()
	lines := []string{fitLineOne, fitLineTwo}

	tests := []struct {
		name  string
		input ExplicitHook
		// expected is the least number of the events of the text (and its shadow).
		expected int
	}{
		{name: "select", input: ExplicitHook{Lines: lines, Start: 1, End: 4, Select: true}, expected: 2},
		{name: "typewriter", input: ExplicitHook{Lines: lines, Start: 1, End: 4, Typewriter: true}, expected: 2},
		{name: "still", input: ExplicitHook{Lines: lines, Start: 1, End: 4}, expected: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			hook := tt.input
			doc := ExplicitDocument(&ExplicitData{Duration: 6, Hook: &hook}, &style)
			assertNoWrap(t, doc, tt.expected)
		})
	}
}

// assertNoWrap: the document has at least least events of the text of the hook's style, every one with \q2 (the
// drawings of the frame, the cursor and the speed lines aside).
func assertNoWrap(t *testing.T, doc string, least int) {
	t.Helper()

	texts := 0

	for line := range strings.SplitSeq(doc, "\n") {
		if !strings.Contains(line, ","+hookStyleName+",,") || strings.Contains(line, `\p1`) {
			continue
		}

		texts++

		assert.Contains(t, line, `\q2`, "libass never wraps the hook: %s", line)
	}

	assert.GreaterOrEqual(t, texts, least)
}

func TestFitExplicitLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		input      string
		typewriter bool
		fits       bool
		scale      [2]int
	}{
		{name: "19 capitals: 82 % of the size", input: fitLineOne, fits: true, scale: [2]int{80, 85}},
		{name: "a short line: larger than the size", input: "СТОП", fits: true, scale: [2]int{fullScaleX, 1000}},
		{name: "28 of the widest: not even at the smallest scale", input: fitWideLine, scale: [2]int{30, 40}},
		{name: "lower case is measured as the capitals it is drawn in", input: "три ошибки в планке", fits: true,
			scale: [2]int{80, 85}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fit := FitExplicitLine(tt.input, tt.typewriter)
			assert.Equal(t, tt.fits, fit.Fits())
			assert.GreaterOrEqual(t, fit.Scale(), tt.scale[0])
			assert.LessOrEqual(t, fit.Scale(), tt.scale[1])
			assert.InDelta(t, 0.9*FrameWidth, fit.Room, 1)
			assert.Equal(t, trainerTwoLineScale, fit.MinScale)
		})
	}

	// The typewriter's two cursors make the line wider, as render fits it (cursorWords).
	plain, typed := FitExplicitLine(fitLineOne, false), FitExplicitLine(fitLineOne, true)
	style := ExplicitStyle()
	words, lines := hookLineWords([]string{fitLineOne})

	assert.Greater(t, typed.Width, plain.Width)
	assert.InDelta(t, linesWidth(cursorWords(words, lines), lines, &style), typed.Width, 1e-6)
	assert.Equal(t, fitScaleOf(cursorWords(words, lines), lines, &style), typed.Scale(), "as render fits it")
}

// TestExplicitHookEndsAtSubtitle: a hook whose text ends when a subtitle starts (reel.clearTexts: the subtitle was
// shown with it for 0.2 s) leaves the subtitle its own place and draws nothing after its end — no overlap.
func TestExplicitHookEndsAtSubtitle(t *testing.T) {
	t.Parallel()

	style := ExplicitStyle()
	data := &ExplicitData{
		Duration: 6, MinOverlap: 0.25,
		Hook:      &ExplicitHook{Lines: []string{fitLineOne, fitLineTwo}, Start: 1, End: 3.8, Select: true},
		Subtitles: []ExplicitSubtitle{{Text: pastText, Start: 3.8, End: 5}},
	}

	doc := ExplicitDocument(data, &style)

	assert.LessOrEqual(t, lastHookEnd(doc), "0:00:03.80", "the hook ends when the subtitle starts")
	assert.Contains(t, doc, "Dialogue: 0,0:00:03.80,0:00:05.00,Main,,0,0,0,,", "the subtitle at its own place")
	assert.Contains(t, doc, `\p1}m `, "the frame of the select animation is drawn")
}

// TestExplicitMinOverlap: a subtitle shown with the hook (or the topic) for 1 s stands under it, and the hook moves up
// to make room for it; one that started 0.03 s before the hook ended (W2.3) stands at its own place, and the hook is
// where it stands alone.
func TestExplicitMinOverlap(t *testing.T) {
	t.Parallel()

	style := ExplicitStyle()

	tests := []struct {
		name  string
		sub   ExplicitSubtitle
		topic bool
		under bool
	}{
		{name: "under the hook for 1 s", sub: ExplicitSubtitle{Text: underText, Start: 2, End: 3}, under: true},
		{name: "0.03 s with the hook", sub: ExplicitSubtitle{Text: pastText, Start: 2.97, End: 4.5}},
		{name: "under the topic for 1 s", sub: ExplicitSubtitle{Text: underText, Start: 2, End: 3}, topic: true,
			under: true},
		{name: "0.03 s with the topic", sub: ExplicitSubtitle{Text: pastText, Start: 2.97, End: 4.5}, topic: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data := &ExplicitData{Duration: 6, Subtitles: []ExplicitSubtitle{tt.sub}, MinOverlap: 0.25}

			var alone, with *textBlock

			if tt.topic {
				title := ExplicitTitle{Text: fitTopic, Start: 1, End: 3, Topic: true}
				data.Titles = []ExplicitTitle{title}
				alone, with = titlePlaceOf(title, nil, &style).topic, titlePlaceOf(title, data.Subtitles, &style).topic
			} else {
				data.Hook = &ExplicitHook{Lines: []string{fitLineOne, fitLineTwo}, Start: 1, End: 3}
				alone, with = explicitHookBlock(data.Hook, nil, &style), explicitHookBlock(data.Hook, data.Subtitles, &style)
			}

			require.NotNil(t, alone)
			require.NotNil(t, with)
			require.NotEqual(t, alone.sel, with.sel, "a subtitle under it moves it")

			doc := ExplicitDocument(data, &style)

			if tt.under {
				assert.Contains(t, doc, ",Main,,0,0,"+strconv.Itoa(with.subtitles)+",,", "under it")
				assert.Contains(t, doc, placeTags(with.sel.center, with.sel.center, 0)+scaleTags(float64(with.sel.scale)))

				return
			}

			assert.Contains(t, doc, ",Main,,0,0,0,,", "at its own place")
			assert.Contains(t, doc, placeTags(alone.sel.center, alone.sel.center, 0)+scaleTags(float64(alone.sel.scale)),
				"where it stands alone")
		})
	}
}

// TestHookWidthWithFFmpeg: libass draws the lines of the hook of reel render as wide as hookTextWidth estimates them
// (by the advances of the font) within 3 %, two lines of 19 and 18 capitals in two lines (none wrapped) within 90 % of the
// width.
func TestHookWidthWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	ctx := t.Context()
	runner := ffmpeg.NewRunner(&config.FFmpeg{Timeout: 2 * time.Minute})
	svc, err := NewService(runner, &config.Subtitles{FontsDir: testFontsDir()}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)

	dir := t.TempDir()
	input, output := filepath.Join(dir, "gray.mp4"), filepath.Join(dir, "hook.mp4")
	runTool(ctx, t, "ffmpeg", "-hide_banner", "-nostdin", "-loglevel", "error", "-y", "-f", "lavfi", "-i",
		"color=c="+trainerGray+":s="+reelSize+":d=3:r=25", "-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", input)

	hook := &ExplicitHook{Lines: []string{fitLineOne, fitLineTwo}, Start: 0, End: 3}
	result, err := svc.BurnExplicit(ctx, &ExplicitData{VideoPath: input, OutputPath: output, Duration: 3, Hook: hook})
	require.NoError(t, err)
	assert.Empty(t, result.FontFallbacks, "the hook in Fira Sans Extra Condensed ExtraBold")

	style := ExplicitStyle()
	block := explicitHookBlock(hook, nil, &style)
	require.NotNil(t, block)

	share := float64(block.sel.scale) / percentBase
	lineHeight := float64(style.Hook.Size) * share
	top := block.sel.center.y - blockHeight(len(block.lines), block.sel.scale, &style)/2
	frame := grayFrame(ctx, t, output, 1.5)

	for i, line := range hook.Lines {
		rows := area{x0: 0, y0: int(top + float64(i)*lineHeight), x1: FrameWidth, y1: int(top + float64(i+1)*lineHeight)}
		left, right, found := peachColumns(frame, rows)
		require.True(t, found, "line %d is drawn in its rows", i+1)

		drawn := float64(right - left + 1)
		estimate := style.hookTextWidth(line) * share
		t.Logf("line %d «%s» at %d %%: estimated %.0f px, drawn %.0f px (%.3f)", i+1, line, block.sel.scale, estimate,
			drawn, drawn/estimate)
		assert.InEpsilon(t, estimate, drawn, widthTolerance, "line %d", i+1)
		assert.LessOrEqual(t, drawn, 0.9*FrameWidth+1, "within 90 percent of the width")
	}

	bottom := int(top + float64(len(block.lines))*lineHeight)
	assert.Zero(t, countPixels(frame, area{x0: 0, y0: bottom + rowTolerance, x1: FrameWidth, y1: FrameHeight}, isPeach),
		"no third line: libass wrapped nothing")
}

// peachColumns are the leftmost and the rightmost columns of the box with a peach pixel.
func peachColumns(frame []byte, b area) (left, right int, found bool) {
	left, right = FrameWidth, -1

	for y := b.y0; y < b.y1; y++ {
		for x := b.x0; x < b.x1; x++ {
			if isPeach(frame[y*FrameWidth+x]) {
				left, right = min(left, x), max(right, x)
			}
		}
	}

	return left, right, right >= 0
}
