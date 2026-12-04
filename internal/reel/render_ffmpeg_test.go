package reel

import (
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/providers/whisper"
	"github.com/Prokud1n/ai-agents/internal/subtitles"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// The synthetic source of the render test: its picture tells the time of the source by its luma (renderLumaBase +
// renderLumaPerSecond × t), its colour is far from grey, and a white box stands in its lower left corner, out of the
// window of a zoom; a tone sounds over every word.
const (
	renderSourceDuration = 14.0
	renderLumaBase       = 20.0
	renderLumaPerSecond  = 8.0
	renderFrames         = 30.0
	renderFrame          = 1.0 / renderFrames
	// lumaTolerance of the time read from the luma, seconds (the encodes round the luma by a level or two).
	lumaTolerance = 0.4
	// greyChroma: a chroma at most this far from 128 is grey.
	greyChroma = 4.0
	// textLuma: a pixel this bright in the dark picture is the white text.
	textLuma = 200
	// underHookCheck: the subtitle under the hook is read this long after it starts (it has faded in), s.
	underHookCheck = 0.25
	// selectGone: the frame and the cursor of the select animation are gone this long after the hook starts
	// (0.95 + 0.28 + 0.44 s and their fade of 0.12 s), s.
	selectGone = 1.85
	// subtitleLine is the height of a line of the subtitles, px.
	subtitleLine = 75
	fontsDir     = "../../assets/fonts"
)

// renderWords are the words of the source (synthetic, in our own words): a pause of 0.9 s between w2 and w3.
func renderWords() []whisper.Word {
	times := [][2]float64{
		{0.5, 1.1}, {1.3, 1.9}, {2.1, 2.7}, {3.6, 4.2}, {4.4, 5.0}, {5.2, 5.8},
		{7.0, 7.6}, {7.8, 8.4}, {8.6, 9.2}, {10.4, 11.0}, {11.2, 11.8}, {12.0, 12.6},
	}
	words := make([]whisper.Word, 0, len(times))

	for _, tm := range times {
		words = append(words, whisper.Word{Word: "проверка", Start: tm[0], End: tm[1]})
	}

	return words
}

// generateRenderSource writes the source of the render test.
func generateRenderSource(t *testing.T, path string, words []whisper.Word) {
	t.Helper()

	format := func(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

	spans := make([]string, 0, len(words))
	for _, w := range words {
		spans = append(spans, `between(t\,`+format(w.Start)+`\,`+format(w.End)+`)`)
	}

	d := format(renderSourceDuration)
	audio := "aevalsrc=if(" + strings.Join(spans, "+") + `\,0.5*sin(2*PI*440*t)\,0):s=48000:d=` + d
	video := "color=c=black:s=360x640:r=30:d=" + d + ",format=yuv420p," +
		"geq=lum=if(lt(X\\,50)*gt(Y\\,560)\\,235\\," + format(renderLumaBase) + "+" + format(renderLumaPerSecond) +
		"*T):cb=170:cr=90," +
		// Tagged bt709: the render converts an untagged (bt601) picture to bt709, which moves the luma of a colour.
		"setparams=colorspace=bt709:color_primaries=bt709:color_trc=bt709:range=tv"

	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-hide_banner", "-nostdin", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", audio, "-f", "lavfi", "-i", video, "-c:v", "libx264", "-crf", "12", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-shortest", path)

	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

// renderTestCut: a teaser (w9–w10), then w6–w8 and w0–w5 swapped (the source order is w0…), the second segment
// closer; subtitles on the teaser, w8 and w3–w5 (none on w0–w2); a section on w3–w5.
const renderTestCut = `{
  "version": 1,
  "opening": {
    "variant": "teaser",
    "teaser": {"from": "w9", "to": "w10"},
    "hook": {"lines": ["ПРОВЕРКА", "РЕНДЕРА"], "until": "w7", "animation": "select_box", "speed_lines": false, "zoom": 1.0}
  },
  "segments": [
    {"from": "w6", "to": "w8", "zoom": 1.0},
    {"from": "w0", "to": "w5", "zoom": 1.5}
  ],
  "subtitles": [
    {"text": "тизер", "from": "w9", "to": "w10", "part": "teaser"},
    {"text": "после хука", "from": "w8", "to": "w8"},
    {"text": "вторая часть,\nдве строки", "from": "w3", "to": "w5"}
  ],
  "subtitle_reveal": "phrase",
  "titles": [{"text": "РАЗДЕЛ", "kind": "section", "at": "w3", "until": "w5"}]
}`

func TestRenderWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	result, video := renderSynthetic(t, renderTestCut)
	tl := result.Timeline

	assertTimeline(t, tl)
	assertReelFile(t, video, tl)
	assertPicture(t, video, tl)
}

// renderSynthetic renders the cut of the synthetic source and returns the result and the reel; the time of the
// render is logged (the speed of the animations: compare with TestRenderWithFFmpeg).
func renderSynthetic(t *testing.T, cut string) (result *RenderResult, video string) {
	t.Helper()

	return renderSyntheticOf(t, cut, generateRenderSource)
}

// renderSyntheticOf is renderSynthetic of the source the generator writes.
func renderSyntheticOf(
	t *testing.T,
	cut string,
	generate func(t *testing.T, path string, words []whisper.Word),
) (result *RenderResult, video string) {
	t.Helper()

	dir := t.TempDir()
	src := filepath.Join(dir, testSource)
	words := renderWords()
	generate(t, src, words)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	runner := ffmpeg.NewRunner(&config.FFmpeg{Timeout: 3 * time.Minute})
	speech := &fakeWhisper{words: words, duration: renderSourceDuration}
	transcriber := transcription.NewService(runner, speech, &config.Whisper{Language: langRU},
		&config.Transcription{SilenceNoiseDB: -30, SilenceMinDuration: 500 * time.Millisecond}, log)

	_, err := NewPreparer(transcriber, runner, log).Prepare(t.Context(), &PrepareData{Source: src, Dir: dir})
	require.NoError(t, err)

	round := filepath.Join(dir, "v1")
	require.NoError(t, os.Mkdir(round, DirMode))
	cutPath := filepath.Join(round, CutFile)
	require.NoError(t, os.WriteFile(cutPath, []byte(cut), FileMode))

	burner, err := subtitles.NewService(runner, &config.Subtitles{FontsDir: testFonts()}, log)
	require.NoError(t, err)

	renderer := NewRenderer(runner, burner, &config.Reel{TopbarLeft: "tg: test", TopbarRight: "2x"}, &config.Subtitles{}, log)
	started := time.Now()
	result, err = renderer.Render(t.Context(), &RenderData{Cut: cutPath, Out: round})
	require.NoError(t, err)
	t.Logf("render of %.2f s of the reel took %s", result.Timeline.Duration, time.Since(started).Round(time.Millisecond))
	assert.Empty(t, result.FontFallbacks)

	saved, err := Load[Timeline](filepath.Join(round, TimelineFile))
	require.NoError(t, err)
	assert.InDelta(t, result.Timeline.Duration, saved.Duration, 1e-9)

	return result, filepath.Join(round, ReelFile)
}

// testFonts is SUBTITLES_FONTS_DIR when set (the media image), otherwise the repository fonts.
func testFonts() string {
	if dir := os.Getenv("SUBTITLES_FONTS_DIR"); dir != "" {
		return dir
	}

	return fontsDir
}

// assertTimeline: the parts in the order of the cut, the kinds of the joints, the words and the loudness.
func assertTimeline(t *testing.T, tl *Timeline) {
	t.Helper()

	require.Len(t, tl.Parts, 4, "the teaser, w6–w8, w0–w2 and w3–w5 (the pause compressed)")
	assert.Equal(t, []PartKind{TeaserPartKind, MainPartKind, MainPartKind, MainPartKind},
		[]PartKind{tl.Parts[0].Kind, tl.Parts[1].Kind, tl.Parts[2].Kind, tl.Parts[3].Kind})
	assert.Equal(t, []string{w9, w6, w0, w3}, []string{tl.Parts[0].From, tl.Parts[1].From, tl.Parts[2].From, tl.Parts[3].From})
	assert.InDelta(t, 1.5, tl.Parts[2].Zoom, 1e-9)

	kinds := make([]JointKind, 0, len(tl.Joints))
	for _, j := range tl.Joints {
		kinds = append(kinds, j.Kind)
	}

	assert.Equal(t, []JointKind{TeaserJointKind, CutJointKind, PauseJointKind}, kinds)
	assert.Len(t, tl.Words, 2+3+6)
	assert.Equal(t, fps30, tl.FPS)

	require.Len(t, tl.Subtitles, 3)
	assert.InDelta(t, tl.Words[0].ReelStart, tl.Subtitles[0].ReelStart, 0.02, "a subtitle starts with the sound of its first word")
	require.NotNil(t, tl.Hook)
	assert.Equal(t, BelowUnderHook, tl.Subtitles[1].UnderHook, "w8 starts under the hook: shown under it")
	assert.Less(t, tl.Subtitles[1].ReelStart, tl.Hook.ReelEnd, "at its time, not shifted to the end of the hook")
	assert.InDelta(t, tl.Parts[1].ReelStart, tl.Hook.ReelStart, 1e-3, "the hook starts the main part")
	assert.InDelta(t, HookMinDuration, tl.Hook.ReelEnd-tl.Hook.ReelStart, renderFrame)
	require.Len(t, tl.Titles, 1)
	assert.GreaterOrEqual(t, tl.Titles[0].ReelStart, tl.Hook.ReelEnd)

	require.NotNil(t, tl.Loudness)
	assert.InDelta(t, RenderLoudness, tl.Loudness.Integrated, 0.5)
	assert.LessOrEqual(t, tl.Loudness.TruePeak, -1.0)
}

// assertReelFile: the video is as long as the timeline, ±1 frame.
func assertReelFile(t *testing.T, path string, tl *Timeline) {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "ffprobe", "-v", "error", "-count_packets", "-select_streams", "v:0",
		"-show_entries", "stream=nb_read_packets,width,height", "-of", "csv=p=0", path).Output()
	require.NoError(t, err)

	fields := strings.Split(strings.TrimSpace(string(out)), ",")
	require.Len(t, fields, 3, string(out))
	assert.Equal(t, []string{"1080", "1920"}, fields[:2])

	frames, err := strconv.Atoi(fields[2])
	require.NoError(t, err)
	assert.InDelta(t, tl.Duration*renderFrames, float64(frames), 1)
}

// assertPicture reads frames of the reel: the order of the parts by the luma, the black-and-white teaser, the zoom of
// the second segment (the white box gone), the subtitle in the upper third while it is shown and nothing there
// without one.
func assertPicture(t *testing.T, path string, tl *Timeline) {
	t.Helper()

	for i, p := range tl.Parts {
		at := (p.ReelStart + p.ReelEnd) / 2
		middle := readRegion(t, path, at, region{x: 340, y: 1000, w: 400, h: 300})
		src := (middle.mean - renderLumaBase) / renderLumaPerSecond

		assert.InDelta(t, p.SrcStart+(at-p.ReelStart), src, lumaTolerance, "part %d shows its piece of the source", i)

		grey := middle.u > 128-greyChroma && middle.u < 128+greyChroma && middle.v > 128-greyChroma &&
			middle.v < 128+greyChroma
		assert.Equal(t, p.Kind == TeaserPartKind, grey, "part %d: u %.1f v %.1f", i, middle.u, middle.v)

		corner := readRegion(t, path, at, region{x: 20, y: 1720, w: 100, h: 100})
		assert.Equal(t, p.Zoom == 1, corner.mean > textLuma, "part %d: the box out of the zoom window (%.0f)", i, corner.mean)
	}

	// W2.2: the subtitle that starts under the hook is shown at its time, under the lines of the hook: its band (one
	// line from the margin the document gives it) is read after the white frame and the cursor of the select animation
	// are gone, while the hook is still shown.
	under := tl.Subtitles[1]
	at := max(under.ReelStart+underHookCheck, tl.Hook.ReelStart+selectGone)
	require.Less(t, at, tl.Hook.ReelEnd-renderFrame)

	band := region{x: 140, y: underHookMargin(t, tl), w: 800, h: subtitleLine}
	assert.Greater(t, readRegion(t, path, at, band).peak, byte(textLuma), "the subtitle under the hook")

	upper := region{x: 200, y: 455, w: 680, h: 150}
	shown := tl.Subtitles[2]
	assert.Greater(t, readRegion(t, path, (shown.ReelStart+shown.ReelEnd)/2, upper).peak, byte(textLuma),
		"the subtitle in the upper third")

	quiet := (tl.Parts[2].ReelStart + tl.Parts[2].ReelEnd) / 2 // w0–w2: no subtitle
	assert.Less(t, readRegion(t, path, quiet, upper).peak, byte(textLuma), "no text without a subtitle")
}

// underHookMargin is the top of the subtitle under the hook (Subtitles[1]) in the document of the explicit texts.
func underHookMargin(t *testing.T, tl *Timeline) int {
	t.Helper()

	style := subtitles.ExplicitStyle()
	sub := tl.Subtitles[1]
	doc := subtitles.ExplicitDocument(&subtitles.ExplicitData{
		Duration:  tl.Duration,
		Subtitles: []subtitles.ExplicitSubtitle{{Text: sub.Text, Start: sub.ReelStart, End: sub.ReelEnd}},
		Hook: &subtitles.ExplicitHook{
			Lines: tl.Hook.Lines, Start: tl.Hook.ReelStart, End: tl.Hook.ReelEnd, Select: true,
		},
	}, &style)

	_, rest, found := strings.Cut(doc, ",Main,,0,0,")
	require.True(t, found)

	value, _, found := strings.Cut(rest, ",")
	require.True(t, found)

	margin, err := strconv.Atoi(value)
	require.NoError(t, err)
	require.Positive(t, margin, "under the hook, not at the place of the style")

	return margin
}

type region struct {
	x, y, w, h int
}

// regionLevels are the mean luma, its brightest pixel and the mean chroma of a region of a frame.
type regionLevels struct {
	mean, u, v float64
	peak       byte
}

// readRegion decodes the frame at the time and reads the region of it (planar 4:4:4).
func readRegion(t *testing.T, path string, at float64, r region) regionLevels {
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

	mean := func(plane []byte) float64 {
		sum := 0
		for _, b := range plane {
			sum += int(b)
		}

		return float64(sum) / float64(len(plane))
	}

	levels := regionLevels{mean: mean(out[:n]), u: mean(out[n : 2*n]), v: mean(out[2*n:])}
	for _, b := range out[:n] {
		levels.peak = max(levels.peak, b)
	}

	return levels
}
