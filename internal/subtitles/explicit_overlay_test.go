package subtitles

import (
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// edgeSlack: a point on the edge of the frame, rounded to a tenth of a pixel.
const edgeSlack = 0.05

func TestSpeedLinesGeometry(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()

	tests := []struct {
		name  string
		lines []string
	}{
		{name: "a short hook", lines: []string{"КОРОТКО"}},
		{name: "two lines", lines: []string{"ЧТО ВЗЯТЬ", "С СОБОЙ В ЗАЛ"}},
		{name: "three long lines", lines: []string{"ОЧЕНЬ ДЛИННЫЙ ХУК ИЗ", "ТРЁХ СТРОК ЧТОБЫ ЗАНЯТЬ", "ВСЮ ШИРИНУ КАДРА"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			words, ranges := hookLineWords(tt.lines)
			sel := selectionOf(words, ranges, &style)
			lines := speedLinesFor(&sel)

			radius := speedLinesClear * FrameWidth // 40 % of the smaller side

			for set := range 13 { // the sets of a second
				wedges := lines.wedges(set)
				// At least 8 of 20: the wedges towards the face (the middle of the frame under the hook) are not drawn
				// (W2.2; 12 before it).
				assert.GreaterOrEqual(t, len(wedges), 8, "set %d", set)
				assert.LessOrEqual(t, len(wedges), 20, "set %d", set)

				for _, w := range wedges {
					// W2.2: the wedges stay off the face (the middle of the frame, 30–60 % of its height).
					assert.False(t, w[0].x > faceLeft*FrameWidth && w[0].x < faceRight*FrameWidth &&
						w[0].y > faceTop*FrameHeight && w[0].y < faceBottom*FrameHeight, "not on the face: %v", w[0])

					for _, p := range w {
						assert.GreaterOrEqual(t, math.Hypot(p.x-lines.center.x, p.y-lines.center.y), radius-edgeSlack,
							"the middle is clear")
						assert.True(t, math.Abs(p.x-sel.center.x) >= sel.frame.x/2 || math.Abs(p.y-sel.center.y) >= sel.frame.y/2,
							"not on the hook: %v", p)
						assert.True(t, p.x >= -edgeSlack && p.x <= FrameWidth+edgeSlack && p.y >= -edgeSlack &&
							p.y <= FrameHeight+edgeSlack, "in the frame: %v", p)
					}

					// The outer points are on the edge: the wedge comes from it.
					for _, p := range w[1:] {
						assert.True(t, onEdge(p), "on the edge: %v", p)
					}
				}
			}

			assert.NotEqual(t, lines.wedges(0), lines.wedges(1), "the set changes")
		})
	}
}

// onEdge: the point is on an edge of the frame.
func onEdge(p point) bool {
	near := func(a, b float64) bool { return math.Abs(a-b) < edgeSlack }

	return near(p.x, 0) || near(p.x, FrameWidth) || near(p.y, 0) || near(p.y, FrameHeight)
}

func TestSpeedLineEvents(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	data := &ExplicitData{Duration: 10, Hook: &ExplicitHook{
		Lines: []string{"ЛИНИИ"}, Start: 2, End: 4.5, Typewriter: true, SpeedLines: true,
	}}

	var lines []string

	for line := range strings.SplitSeq(ExplicitDocument(data, &style), "\n") {
		if strings.HasPrefix(line, "Dialogue: 1,") && strings.Contains(line, `\p1`) {
			lines = append(lines, line)
		}
	}

	// A set every 0.08 s over the first second: 13 sets, the last one shorter.
	require.Len(t, lines, 13)
	assert.True(t, strings.HasPrefix(lines[0], "Dialogue: 1,0:00:02.00,0:00:02.08,Hook,"))
	assert.Contains(t, lines[len(lines)-1], ",0:00:03.00,Hook,", "they end 1 s into the hook")
	assert.Contains(t, lines[0], `\1a&H10&\p1}`, "white, almost opaque at first")
	assert.Contains(t, lines[len(lines)-1], `\t(\1a&HFF&)`, "faded out at the end")
	assert.NotContains(t, lines[5], `\t(`, "no fade before the last 0.3 s")
}

func TestTimecode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		ms       int
		expected string
	}{
		{ms: 0, expected: "00:00:00.000"},
		{ms: 1050, expected: "00:00:01.050"},
		{ms: 62_340, expected: "00:01:02.340"},
		{ms: 3_723_004, expected: "01:02:03.004"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, timecode(tt.ms))
		})
	}
}

func TestCameraEvents(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	doc := ExplicitDocument(&ExplicitData{Duration: 8, Camera: &ExplicitSpan{Start: 0, End: 2.83}}, &style)

	var codes []string

	for line := range strings.SplitSeq(doc, "\n") {
		if strings.Contains(line, ",Main,") && strings.Contains(line, "}00:00:") {
			codes = append(codes, line)
		}
	}

	// 20 times a second from 0 to the end of the teaser, the last one shorter.
	require.Len(t, codes, 57)
	assert.True(t, strings.HasPrefix(codes[0], "Dialogue: 1,0:00:00.00,0:00:00.05,Main,"))
	assert.True(t, strings.HasSuffix(codes[0], "}00:00:00.000"))
	assert.Contains(t, codes[20], "0:00:01.00,0:00:01.05,Main,")
	assert.True(t, strings.HasSuffix(codes[20], "}00:00:01.000"))
	assert.True(t, strings.HasSuffix(codes[56], "}00:00:02.800"))
	assert.Contains(t, codes[56], ",0:00:02.80,0:00:02.83,")

	// The still elements over the whole teaser: the texts of the interface, the red dot.
	for _, want := range []string{"}REC\n", "}4K 30\n", "}ISO 200 1/60 F1.8\n", `\1c&H3539E5&\p1}`} {
		assert.Contains(t, doc, want)
	}

	assert.Len(t, cameraItems(&style), strings.Count(doc, "Dialogue: 1,0:00:00.00,0:00:02.83,Main,"))

	assert.NotContains(t, ExplicitDocument(&ExplicitData{Duration: 8}, &style), "REC", "no camera without a teaser")
}

// TestCameraItemsPlaces: every element of the interface is in the frame, clear of the top line (its band 250..322)
// and of the subtitles (their top at 455), and the elements do not cover each other.
func TestCameraItemsPlaces(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()
	first, _ := cameraRows(&style)
	items := append(cameraItems(&style), cameraText(timecode(0), cameraTimecodeX, first))

	for i, item := range items {
		assertCameraBox(t, i, item.box, &style)
	}

	for i := range items {
		for j := range i {
			if cornerItem(i) || cornerItem(j) {
				continue // the corners stand around the others
			}

			a, b := items[i].box, items[j].box
			apart := a[1].x <= b[0].x || b[1].x <= a[0].x || a[1].y <= b[0].y || b[1].y <= a[0].y
			assert.True(t, apart, "items %d and %d: %v %v", j, i, b, a)
		}
	}
}

// cornerItem: the item of cameraItems is the corners of the frame or of the autofocus.
func cornerItem(i int) bool {
	return i == cameraFrameItem || i == cameraFocusItem
}

// assertCameraBox: the box of the item i is in the frame, clear of the top line and, under the top of the subtitles,
// under their lines (the corners of the frame are checked by their arms at the top).
func assertCameraBox(t *testing.T, i int, box [2]point, style *Style) {
	t.Helper()

	top, bottom := style.topbarSpan()

	assert.True(t, box[0].x >= 0 && box[0].y >= 0 && box[1].x <= FrameWidth && box[1].y <= FrameHeight,
		"item %d in the frame: %v", i, box)

	if i == cameraFrameItem {
		box = [2]point{box[0], {x: box[1].x, y: box[0].y + cameraArm}}
	}

	assert.True(t, box[1].y <= float64(top) || box[0].y >= float64(bottom), "item %d clear of the top line: %v",
		i, box)

	if box[1].y >= float64(style.Layout.MarginTop) {
		lines := float64(style.Layout.MaxLines*style.Text.Size) * lineHeightFactor
		assert.GreaterOrEqual(t, box[0].y, float64(style.Layout.MarginTop)+lines, "item %d under the subtitles: %v", i,
			box)
	}
}

// The indexes of the corners in cameraItems.
const (
	cameraFrameItem = 4
	cameraFocusItem = 5
)
