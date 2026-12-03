package reel

import (
	"os/exec"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renderAnimCut: the teaser (w9–w10) with the interface of the camera, then the typed hook with the speed lines over
// the closer main part, the words of the subtitles revealed as they are said.
const renderAnimCut = `{
  "version": 1,
  "opening": {
    "variant": "teaser",
    "teaser": {"from": "w9", "to": "w10"},
    "hook": {"lines": ["ПРОВЕРКА", "ПЕЧАТИ"], "until": "w7", "animation": "typewriter", "speed_lines": true, "zoom": 1.3}
  },
  "segments": [
    {"from": "w6", "to": "w8", "zoom": 1.0},
    {"from": "w0", "to": "w5", "zoom": 1.0}
  ],
  "subtitles": [
    {"text": "тизер в кадре", "from": "w9", "to": "w10", "part": "teaser"},
    {"text": "после хука", "from": "w8", "to": "w8"},
    {"text": "слова по одному,\nпо мере речи", "from": "w3", "to": "w5"}
  ],
  "subtitle_reveal": "words",
  "titles": []
}`

// Where the animations are read on the 1080×1920 reel.
var (
	// hookZone is inside the frame of the hook (its two lines at the top, under the top line): no speed line there.
	hookZone = region{x: 300, y: 430, w: 480, h: 200}
	// recZone is inside the red dot of «● REC» (its middle at 71, 365, radius 11).
	recZone = region{x: 64, y: 358, w: 14, h: 14}
	// The bands along the right and the bottom edges, where the speed lines start (the white box of the source is in
	// the lower left corner).
	rightBand  = region{x: 1050, y: 600, w: 30, h: 1300}
	bottomBand = region{x: 300, y: 1890, w: 780, h: 30}
	// subtitleZone holds the two lines of a subtitle (their top at 455, 75 px a line).
	subtitleZone = region{x: 140, y: 450, w: 800, h: 165}
)

const (
	// hookLuma: a pixel this bright in the hook zone is the peach hook (Y′ about 164; the picture is under 100).
	hookLuma = 130
	// redChroma: the Cr of the red dot (E53935: about 200); the grey teaser is 128, the picture of the source 90.
	redChroma = 160
	// typedPixels: the whole hook in the zone is at least this many bright pixels.
	typedPixels = 1000
	// revealCheck: the first word is read this long after its sound starts (the line has faded in, the next word of
	// the text is revealed 0.4 s later), s.
	revealCheck = 0.25
)

func TestRenderAnimationsWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	result, video := renderSynthetic(t, renderAnimCut)
	tl := result.Timeline
	require.NotNil(t, tl.Hook)
	require.Equal(t, TeaserPartKind, tl.Parts[0].Kind)

	start, end := tl.Hook.ReelStart, tl.Hook.ReelEnd

	// The typewriter: at the first frame of the hook less is typed than at its end.
	first := countAbove(t, video, start+renderFrame/2, hookZone, hookLuma)
	last := countAbove(t, video, end-0.3, hookZone, hookLuma) // before the fade out
	assert.Greater(t, last, typedPixels, "the hook typed by its end")
	assert.Less(t, first*3, last, "first frame %d bright pixels, the end %d", first, last)

	// The speed lines: white at the edges in the first half second of the hook, none after 1.5 s.
	early := countAbove(t, video, start+0.3, rightBand, textLuma) +
		countAbove(t, video, start+0.3, bottomBand, textLuma)
	late := countAbove(t, video, start+1.5, rightBand, textLuma) +
		countAbove(t, video, start+1.5, bottomBand, textLuma)
	assert.Positive(t, early, "speed lines at the edges")
	assert.Zero(t, late, "no speed lines after 1.5 s")

	// The reveal of the words: when the first word of «слова по одному, по мере речи» is said (after the fade in of
	// the line) only it is opaque white, the rest translucent; at the end of the line all of it is.
	sub := tl.Subtitles[2]
	require.Empty(t, sub.UnderHook)

	said := countAbove(t, video, sub.ReelStart+revealCheck, subtitleZone, textLuma)
	whole := countAbove(t, video, sub.ReelEnd-revealCheck/2, subtitleZone, textLuma)
	assert.Positive(t, said, "the first word is opaque")
	assert.Less(t, said*2, whole, "the first word %d bright pixels, the whole line %d", said, whole)

	// The camera interface: the red dot of REC over the black-and-white teaser, not over the main part.
	teaser := tl.Parts[0]
	assert.Greater(t, readRegion(t, video, (teaser.ReelStart+teaser.ReelEnd)/2, recZone).v, float64(redChroma),
		"the red dot of REC on the teaser")
	assert.Less(t, readRegion(t, video, end+0.5, recZone).v, float64(redChroma), "no REC after the teaser")
}

// countAbove counts the pixels of the region of the frame at the time whose luma is above the level.
func countAbove(t *testing.T, path string, at float64, r region, level byte) int {
	t.Helper()

	crop := "crop=" + strconv.Itoa(r.w) + ":" + strconv.Itoa(r.h) + ":" + strconv.Itoa(r.x) + ":" + strconv.Itoa(r.y) +
		",format=yuv444p"
	args := []string{
		"-hide_banner", "-nostdin", "-loglevel", "error", "-ss", strconv.FormatFloat(at, 'f', 3, 64), "-i", path,
		"-frames:v", "1", "-vf", crop, "-f", "rawvideo", "-",
	}
	out, err := exec.CommandContext(t.Context(), "ffmpeg", args...).Output()
	require.NoError(t, err)

	n := r.w * r.h
	require.Len(t, out, 3*n)

	count := 0

	for _, b := range out[:n] {
		if b > level {
			count++
		}
	}

	return count
}
