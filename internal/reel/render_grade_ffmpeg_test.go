package reel

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/providers/whisper"
)

// renderGradeCut: no hook text, no subtitles nor titles — nothing drawn over the thirds of the frame but the top line;
// the second segment closer (its shadow of the top by the zoom window).
const renderGradeCut = `{
  "version": 1,
  "opening": {
    "variant": "hook",
    "hook": {"lines": [], "until": "w1", "animation": "none", "speed_lines": false, "zoom": 1.0}
  },
  "segments": [{"from": "w0", "to": "w4", "zoom": 1.0}, {"from": "w5", "to": "w8", "zoom": 1.3}],
  "subtitles": [],
  "subtitle_reveal": "phrase",
  "titles": []
}`

// The thirds of the light source, Y′: a light wall over a darker bottom, as the source of the live run (153 / 130 / 96).
const (
	lightTop    = "160"
	lightMiddle = "130"
	lightBottom = "95"
	// gradeTopGap: the upper third of the reel is at least this much darker than its lower third (the trainer's 78 over
	// 94; the criterion of the product's T3.28 is 10).
	gradeTopGap = 10.0
)

// The thirds of the reel read for the grade, clear of the top line (its middle at 286) and of the white box.
var (
	upperThird = region{x: 200, y: 340, w: 680, h: 300}
	lowerThird = region{x: 200, y: 1300, w: 680, h: 600}
)

// generateLightSource writes a source with a light top over a darker bottom, a tone over every word.
func generateLightSource(t *testing.T, path string, words []whisper.Word) {
	t.Helper()

	spans := make([]string, 0, len(words))
	for _, w := range words {
		spans = append(spans, `between(t\,`+formatTime3(w.Start)+`\,`+formatTime3(w.End)+`)`)
	}

	d := formatTime3(renderSourceDuration)
	audio := "aevalsrc=if(" + strings.Join(spans, "+") + `\,0.5*sin(2*PI*440*t)\,0):s=48000:d=` + d
	video := "color=c=black:s=360x640:r=30:d=" + d + ",format=yuv420p," +
		"geq=lum=if(lt(Y\\,H/3)\\," + lightTop + "\\,if(lt(Y\\,2*H/3)\\," + lightMiddle + "\\," + lightBottom +
		")):cb=128:cr=128,setparams=colorspace=bt709:color_primaries=bt709:color_trc=bt709:range=tv"

	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-hide_banner", "-nostdin", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", audio, "-f", "lavfi", "-i", video, "-c:v", "libx264", "-crf", "12", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-shortest", path)

	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func formatTime3(v float64) string {
	return strconv.FormatFloat(v, 'f', 3, 64)
}

// TestRenderGradeWithFFmpeg: the colour of the frame is fitted to the luma of the source (W2.2): a light top over a
// darker bottom comes out with the top darker than the bottom, the reel darker than the source.
func TestRenderGradeWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	result, video := renderSyntheticOf(t, renderGradeCut, generateLightSource)

	for _, p := range result.Timeline.Parts {
		at := (p.ReelStart + p.ReelEnd) / 2
		top, bottom := readRegion(t, video, at, upperThird).mean, readRegion(t, video, at, lowerThird).mean
		t.Logf("the reel at zoom %.1f: the upper third %.1f, the lower %.1f", p.Zoom, top, bottom)
		assert.Less(t, top, bottom-gradeTopGap, "the top darker than the bottom at zoom %.1f", p.Zoom)
		assert.Less(t, top, 120.0, "the light wall in shadow")
	}
}
