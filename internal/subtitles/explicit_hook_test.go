package subtitles

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// longHookLine is the first of three long lines of a hook.
const longHookLine = "ОЧЕНЬ ДЛИННЫЙ ХУК ИЗ"

func TestExplicitStyle(t *testing.T) {
	t.Parallel()

	style, trainer := ExplicitStyle(), DefaultStyle()

	assert.Equal(t, 153, style.Hook.Size, "a quarter larger than the trainer's 122")
	assert.LessOrEqual(t, float64(FrameWidth-2*style.hookMarginSide()), 0.9*FrameWidth, "lines up to 0.9 of the width")
	assert.Equal(t, 122, trainer.Hook.Size, "the product's style does not change")
}

// TestExplicitHookBlock: the subtitles shown with the hook stand under its lines, the hook and two lines of them in
// the top 38 % of the frame (W2.2): the hook moves up to the top line and is made smaller, the subtitles are never
// pushed lower.
func TestExplicitHookBlock(t *testing.T) {
	t.Parallel()

	style := ExplicitStyle()
	hooks := map[string][]string{
		"a hook of 1 line":  {"3 ОШИБКИ"},
		"a hook of 2 lines": {"3 ОШИБКИ В ПЛАНКЕ,", "КОТОРЫЕ ДЕЛАЮТ ВСЕ"},
		"a hook of 3 lines": {longHookLine, "ТРЁХ СТРОК ЧТОБЫ", "ЗАНЯТЬ ВСЮ ШИРИНУ"},
	}
	subs := map[string]string{"1 line": "под хуком", "2 lines": "под хуком\nв две строки"}

	limit := explicitTextBottom * FrameHeight

	for hookName, lines := range hooks {
		for subName, text := range subs {
			t.Run(hookName+", the subtitle of "+subName, func(t *testing.T) {
				t.Parallel()

				hook := &ExplicitHook{Lines: lines, Start: 1, End: 3, Typewriter: true}
				sub := []ExplicitSubtitle{{Text: text, Start: 1.5, End: 2.5}}

				block := explicitHookBlock(hook, sub, &style)
				require.NotNil(t, block)

				top := block.sel.center.y - blockHeight(len(block.lines), block.sel.scale, &style)/2
				subBottom := float64(block.subtitles) + float64(lineCount(text)*style.Text.Size)*lineHeightFactor

				assert.GreaterOrEqual(t, top, float64(topbarBottom(&style)+style.Hook.Gap)-1, "under the top line")
				assert.GreaterOrEqual(t, float64(block.subtitles), block.bottom(&style)+float64(style.Hook.Gap)-1,
					"the subtitle under the hook")
				assert.LessOrEqual(t, subBottom, limit+1, "in the top 0.38 of the frame")

				doc := ExplicitDocument(&ExplicitData{Duration: 4, Subtitles: sub, Hook: hook}, &style)
				assert.Contains(t, doc, ",Main,,0,0,"+strconv.Itoa(block.subtitles)+",,", "the subtitle at its place")
			})
		}
	}
}

// TestExplicitBlockOverFace: a hook or a topic of three lines without subtitles stays in the top 38 % too (W2.2).
func TestExplicitBlockOverFace(t *testing.T) {
	t.Parallel()

	style := ExplicitStyle()
	lines := []string{longHookLine, "ТРЁХ СТРОК ЧТОБЫ", "ЗАНЯТЬ ВСЮ ШИРИНУ"}

	hook := explicitHookBlock(&ExplicitHook{Lines: lines, Start: 1, End: 3, Select: true}, nil, &style)
	require.NotNil(t, hook)
	assert.LessOrEqual(t, hook.bottom(&style), explicitTextBottom*FrameHeight+1, "the hook")

	topic := titlePlaceOf(ExplicitTitle{Text: strings.Join(lines, "\n"), Start: 4, End: 6, Topic: true}, nil, &style)
	require.NotNil(t, topic.topic)
	assert.LessOrEqual(t, topic.topic.bottom(&style), explicitTextBottom*FrameHeight+1, "the topic")
}

func TestExplicitHookBlockAlone(t *testing.T) {
	t.Parallel()

	style := ExplicitStyle()
	hook := &ExplicitHook{Lines: []string{"ХУК"}, Start: 1, End: 3}

	alone := explicitHookBlock(hook, []ExplicitSubtitle{{Text: "после", Start: 3, End: 4}}, &style)
	require.NotNil(t, alone)
	assert.Equal(t, selectionOf(alone.words, alone.lines, &style), alone.sel, "no subtitle with it: the style's place")
	assert.Zero(t, alone.subtitles)

	assert.Nil(t, explicitHookBlock(&ExplicitHook{Start: 1, End: 3}, nil, &style), "no lines: nothing drawn")

	// A hook without lines: the subtitle under it at its own place.
	doc := ExplicitDocument(&ExplicitData{
		Duration: 4, Subtitles: []ExplicitSubtitle{{Text: "речь", Start: 1, End: 2}}, Hook: &ExplicitHook{Start: 1, End: 3},
	}, &style)
	assert.Contains(t, doc, ",Main,,0,0,0,,")
	assert.NotContains(t, doc, ",Hook,,")
}

func TestExplicitTopic(t *testing.T) {
	t.Parallel()

	style := ExplicitStyle()
	data := &ExplicitData{
		Duration: 8,
		Subtitles: []ExplicitSubtitle{
			{Text: "а если делать планку\nкаждый день", Start: 3, End: 5},
		},
		Titles: []ExplicitTitle{{Text: "ПОЧЕМУ ПЛАНКА НЕ\nРАБОТАЕТ У НОВИЧКОВ", Start: 2.5, End: 6, Topic: true}},
	}

	doc := ExplicitDocument(data, &style)
	place := titlePlaceOf(data.Titles[0], data.Subtitles, &style)
	require.NotNil(t, place.topic)

	events := 0

	for line := range strings.SplitSeq(doc, "\n") {
		if strings.Contains(line, ",Hook,,") {
			events++

			assert.Contains(t, line, "0:00:02.50,0:00:06.00", "still, at its time")
			assert.Contains(t, line, `\fad(150,150)`)
			assert.Contains(t, line, "ПОЧЕМУ ПЛАНКА НЕ\\NРАБОТАЕТ У НОВИЧКОВ")
		}
	}

	assert.Equal(t, 2, events, "the soft shadow and the text, in the hook's style")
	assert.NotContains(t, doc, ",Section,,", "not a section heading")
	assert.Contains(t, doc, ",Main,,0,0,"+strconv.Itoa(place.subtitles)+",,", "the subtitle under the topic")
	assert.LessOrEqual(t, float64(place.subtitles+2*style.Text.Size)+float64(2*style.Text.Size)*(lineHeightFactor-1),
		explicitTextBottom*FrameHeight+1)
}
