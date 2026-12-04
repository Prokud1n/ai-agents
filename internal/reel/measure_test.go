package reel

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/providers/whisper"
)

// The synthetic round of the measure and frames tests: four words of tone in a 4-second reel, a pause of 0.7 s
// between the second and the third, a joint in that pause and one in the middle of the last word.
var (
	roundWords = []whisper.Word{
		{Word: wordOne, Start: 0.2, End: 0.8},
		{Word: wordTwo, Start: 0.9, End: 1.5},
		{Word: wordThree, Start: 2.2, End: 2.8},
		{Word: wordFour, Start: 2.9, End: 3.6},
	}
	roundDuration = 4.0
)

const (
	pauseStart = 1.5
	pauseEnd   = 2.2
)

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// roundTimeline is the timeline of the synthetic round: the words in one main part, as the render would write it.
func roundTimeline() *Timeline {
	t := &Timeline{
		Duration: roundDuration, FPS: "30/1",
		Parts: []TimelinePart{{Kind: MainPartKind, From: w0, To: w3, SrcStart: 0, SrcEnd: roundDuration, ReelEnd: roundDuration, Zoom: 1}},
		Joints: []TimelineJoint{
			{ReelTime: 1.85, SrcBefore: 1.85, SrcAfter: 7.5, WordBefore: idW1, WordAfter: w2, Kind: CutJointKind},
			{ReelTime: 3.25, SrcBefore: 9, SrcAfter: 9.6, WordBefore: w3, WordAfter: w3, Kind: PauseJointKind},
		},
		Subtitles: []TimelineSubtitle{{Index: 0, Text: oneTwo, ReelStart: 0.25, ReelEnd: 1.5}, {Index: 1, Text: "планка растяжка", ReelStart: 2.1, ReelEnd: 3.6}},
		Titles:    []TimelineTitle{{Index: 0, Kind: SectionTitleKind, Text: "ТРИ", ReelStart: 2.3, ReelEnd: 3.6}},
		Hook:      &TimelineHook{ReelStart: 0, ReelEnd: 2, Lines: []string{"ХУК"}},
	}

	for i, w := range roundWords {
		t.Words = append(t.Words, TimelineWord{ID: WordID(i), ReelStart: w.Start, ReelEnd: w.End})
	}

	return t
}

func roundCut() *Cut {
	return &Cut{
		Version:   CutVersion,
		Segments:  []CutSegment{{From: w0, To: w3, Zoom: 1}},
		Subtitles: []Subtitle{{Text: oneTwo, From: w0, To: idW1}, {Text: "планка растяжка", From: w2, To: w3}},
		Titles:    []Title{{Text: "ТРИ", Kind: SectionTitleKind, At: w2, Until: UntilEnd}},
	}
}

// writeRound writes the run of the synthetic round: transcript.json in the run, timeline.json and cut.json (and
// reel.mp4 with ffmpeg) in v1/; returns the round directory.
func writeRound(t *testing.T, withVideo bool) string {
	t.Helper()

	run := t.TempDir()
	round := filepath.Join(run, "v1")
	require.NoError(t, os.Mkdir(round, DirMode))

	transcript := &Transcript{Language: langRU, Duration: roundDuration}
	for i, w := range roundWords {
		transcript.Words = append(transcript.Words, Word{ID: WordID(i), Word: w.Word, Start: w.Start, End: w.End})
	}

	require.NoError(t, Save(filepath.Join(run, TranscriptFile), transcript))
	require.NoError(t, Save(filepath.Join(round, TimelineFile), roundTimeline()))
	require.NoError(t, Save(filepath.Join(round, CutFile), roundCut()))

	if withVideo {
		generateToneVideo(t, filepath.Join(round, ReelFile), roundWords, roundDuration)
	} else {
		require.NoError(t, os.WriteFile(filepath.Join(round, ReelFile), []byte("reel"), FileMode))
	}

	return round
}

func TestMeasureWithFFmpeg(t *testing.T) {
	t.Parallel()
	requireFFmpeg(t)

	round := writeRound(t, true)
	runner := ffmpeg.NewRunner(&config.FFmpeg{})

	result, err := NewMeasurer(runner, discardLog()).Measure(t.Context(), round)
	require.NoError(t, err)

	saved, err := Load[Measure](filepath.Join(round, MeasureFile))
	require.NoError(t, err)

	m := result.Measure
	assert.Equal(t, m, saved)
	assert.Equal(t, ReelThreshold, result.ThresholdSource, "no levels.json in the run")
	assert.Equal(t, ReelThreshold, m.ThresholdSource)
	assert.InDelta(t, roundDuration, m.Duration, 0.1)
	require.NotNil(t, m.Loudness)
	assert.Negative(t, m.Loudness.Integrated)

	require.Len(t, m.Pauses, 1, "the gap of 0.1 s and the silence at the edges are not pauses")
	assert.InDelta(t, pauseStart, m.Pauses[0].ReelStart, 0.05)
	assert.InDelta(t, pauseEnd, m.Pauses[0].ReelEnd, 0.05)

	require.Len(t, m.Joints, 2)
	assert.False(t, m.Joints[0].SpeechAtCut, "a joint in the pause")
	assert.True(t, m.Joints[1].SpeechAtCut, "a joint in the middle of a word")
	assert.Less(t, m.Joints[0].DBAfter, m.Joints[0].Threshold)

	require.Len(t, m.Subtitles, 2)
	assert.InDelta(t, 0.05, m.Subtitles[0].Lag, 0.04, "shown 0.05 s after the tone")
	assert.InDelta(t, -0.1, m.Subtitles[1].Lag, 0.04, "shown 0.1 s before the tone")
	assert.InDelta(t, 1.25, m.Subtitles[0].Shown, 1e-9)
	assert.Equal(t, SoundOnsetSource, m.Subtitles[0].Onset, "the tone starts after silence: found by the sound")
	assert.Equal(t, SoundOnsetSource, m.Subtitles[1].Onset)

	require.Len(t, m.Titles, 1)
	assert.InDelta(t, 0.1, m.Titles[0].Lag, 0.04)
	assert.Equal(t, SoundOnsetSource, m.Titles[0].Onset)

	assert.NotNil(t, m.Luma)
}

// fakeMeter measures nothing: silence of the reel's length.
type fakeMeter struct{}

func (fakeMeter) Duration(context.Context, string) (float64, error) {
	return roundDuration, nil
}

func (fakeMeter) MeasureLoudness(context.Context, string) (*ffmpeg.Loudness, error) {
	return &ffmpeg.Loudness{Integrated: -15, TruePeak: -1.5, Range: 4}, nil
}

func (fakeMeter) AudioLevels(context.Context, string) (*ffmpeg.Levels, error) {
	return &ffmpeg.Levels{Window: ffmpeg.LevelWindow, DB: make([]float64, int(roundDuration/ffmpeg.LevelWindow))}, nil
}

func (fakeMeter) MeanLuma(context.Context, string, []float64, bool, float64) (ffmpeg.Luma, error) {
	return ffmpeg.Luma{Mean: 100, Top: 90, Bottom: 110}, nil
}

func TestMeasureWithoutContrast(t *testing.T) {
	t.Parallel()

	round := writeRound(t, false)

	result, err := NewMeasurer(fakeMeter{}, discardLog()).Measure(t.Context(), round)
	require.NoError(t, err)

	m := result.Measure
	assert.Equal(t, NoThreshold, result.ThresholdSource)
	assert.Empty(t, m.Pauses)
	assert.Equal(t, &MeasureLoudness{Integrated: -15, TruePeak: -1.5, LRA: 4}, m.Loudness)
	assert.Equal(t, &Luma{Mean: 100, Top: 90, Bottom: 110}, m.Luma)

	for _, j := range m.Joints {
		assert.False(t, j.SpeechAtCut)
		assert.Zero(t, j.Threshold)
	}

	assert.Equal(t, []MeasureSubtitle{
		{Index: 0, Lag: 0.05, Onset: WhisperOnsetSource, Shown: 1.25},
		{Index: 1, Lag: -0.1, Onset: WhisperOnsetSource, Shown: 1.5},
	}, m.Subtitles, "the onsets are the starts by Whisper")
	assert.Equal(t, []MeasureTitle{{Index: 0, Lag: 0.1, Onset: WhisperOnsetSource}}, m.Titles)
	assert.Equal(t, NoThreshold, m.ThresholdSource)

	data, err := os.ReadFile(filepath.Join(round, MeasureFile))
	require.NoError(t, err)
	assert.Contains(t, string(data), `"pauses": []`)
}

func TestMeasureNeedsARound(t *testing.T) {
	t.Parallel()

	_, err := NewMeasurer(fakeMeter{}, discardLog()).Measure(t.Context(), t.TempDir())

	require.ErrorIs(t, err, ErrNoRound)
}

func TestScanTeaserSubtitle(t *testing.T) {
	t.Parallel()

	tl := &Timeline{
		Parts: []TimelinePart{{Kind: TeaserPartKind}, {Kind: MainPartKind}},
		Words: []TimelineWord{
			{ID: w5, ReelStart: 0.3, ReelEnd: 0.6, Part: 0},
			{ID: idW1, ReelStart: 2.0, ReelEnd: 2.4, Part: 1},
			{ID: w5, ReelStart: 4.0, ReelEnd: 4.3, Part: 1},
		},
		Subtitles: []TimelineSubtitle{{Index: 0, ReelStart: 0.4, ReelEnd: 0.6}, {Index: 1, ReelStart: 3.9, ReelEnd: 4.3}},
	}
	cut := &Cut{Subtitles: []Subtitle{
		{From: w5, To: w5, Part: TeaserSubtitlePart},
		{From: w5, To: w5},
	}}

	got := (&soundScan{}).subtitles(tl, cut)

	assert.Equal(t, []MeasureSubtitle{
		{Index: 0, Lag: 0.1, Onset: WhisperOnsetSource, Shown: 0.2},
		{Index: 1, Lag: -0.1, Onset: WhisperOnsetSource, Shown: 0.4},
	}, got)
}

func TestScanSameSourceJoint(t *testing.T) {
	t.Parallel()

	got := (&soundScan{}).joints([]TimelineJoint{
		{ReelTime: 3, SrcBefore: 10.5, SrcAfter: 10.5, Kind: CutJointKind},  // the zoom changes, the source goes on
		{ReelTime: 6, SrcBefore: 13.5, SrcAfter: 20.25, Kind: CutJointKind}, // a splice
	})

	require.Len(t, got, 2)
	assert.True(t, got[0].SameSource)
	assert.False(t, got[1].SameSource)
}

func TestScanSubtitleUnderHook(t *testing.T) {
	t.Parallel()

	tl := roundTimeline()
	// W2.2: a subtitle under the hook is shown at its time — its lag is that of any subtitle, the field goes on.
	tl.Subtitles = []TimelineSubtitle{
		{Index: 0, ReelStart: 0.25, ReelEnd: 1.5, UnderHook: BelowUnderHook},
		{Index: 1, ReelStart: 2.3, ReelEnd: 3.6},
	}

	got := (&soundScan{}).subtitles(tl, roundCut())

	assert.Equal(t, []MeasureSubtitle{
		{Index: 0, Lag: 0.05, Onset: WhisperOnsetSource, Shown: 1.25, UnderHook: BelowUnderHook},
		{Index: 1, Lag: 0.1, Onset: WhisperOnsetSource, Shown: 1.3},
	}, got)

	// A timeline of before W2.2: the hidden subtitle is not shown, no lag.
	tl.Subtitles[0].UnderHook = hiddenUnderHook
	got = (&soundScan{}).subtitles(tl, roundCut())
	assert.Equal(t, MeasureSubtitle{Index: 0, Onset: NoOnsetSource, UnderHook: hiddenUnderHook}, got[0])
}

func TestSameSourceCaption(t *testing.T) {
	t.Parallel()

	got := jointShots([]TimelineJoint{{ReelTime: 3, SrcBefore: 10.5, SrcAfter: 10.5, Kind: CutJointKind}}, 25)

	require.Len(t, got, 2)
	assert.Equal(t, "3.00 s cut zoom before", got[0].caption)
}

func TestScanTopicLag(t *testing.T) {
	t.Parallel()

	// The topic on the second word, said under the hook (0–2 s), is shown from the end of the hook: no lag; a section
	// there would be late by 1.1 s.
	tl := roundTimeline()
	tl.Titles = []TimelineTitle{{Index: 0, Kind: TopicTitleKind, Text: topicTitle, ReelStart: 2, ReelEnd: 3.6}}

	cut := roundCut()
	cut.Titles = []Title{{Text: topicTitle, Kind: TopicTitleKind, At: idW1, Until: UntilEnd}}

	got := (&soundScan{}).titles(tl, cut)
	assert.Equal(t, []MeasureTitle{{Index: 0, Lag: 0, Onset: WhisperOnsetSource, Shown: new(1.6)}}, got,
		"the topic is on the screen 1.6 s")

	cut.Titles[0].Kind = SectionTitleKind
	got = (&soundScan{}).titles(tl, cut)
	assert.Equal(t, []MeasureTitle{{Index: 0, Lag: 1.1, Onset: WhisperOnsetSource}}, got)
}
