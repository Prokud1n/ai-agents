package roughcut

import (
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// SpanData is a piece of the speech cut out of the source alone (reel render, W1.2): the words From..To (indexes, both
// included) of Words, everything else removed.
type SpanData struct {
	Words []transcription.Word
	From  int
	To    int
	// Levels of the source sound (levels.json); nil or without contrast — the margins around the words.
	Levels *ffmpeg.Levels
	// Duration of the source on the timeline of the words (SourceDuration).
	Duration float64
	// FrameRate of the render (TargetFrameRate): the cut points are on its grid.
	FrameRate float64
	// MaxPause: a pause inside the piece heard longer than this is compressed to a breath.
	MaxPause float64
}

// CutSpan is the kept intervals of the piece, on the frame grid, in the order of the source: the start at the sound of
// its first word (with the lead before it, never into the sound of the removed word before it — removedBorder), the
// end after the tail of the sound of its last word (never into the sound of the removed word after it), the pauses
// inside heard longer than MaxPause compressed to breathPause (cutGrid.pause), as the rough cut places them. Without
// the contrast of the levels the margins around the words (defaultPadBefore, defaultPadAfter) are kept, and a longer
// pause is cut down to them. Nil for a piece out of the words.
func CutSpan(d *SpanData) []Interval {
	if d.From < 0 || d.To < d.From || d.To >= len(d.Words) {
		return nil
	}

	removed := make([]CutReason, len(d.Words))
	for i := range removed {
		if i < d.From || i > d.To {
			removed[i] = EditCutReason
		}
	}

	settings := effectiveSettings(Settings{MaxPause: d.MaxPause, PadBefore: defaultPadBefore, PadAfter: defaultPadAfter})

	var grid *cutGrid
	if levels := newSpeechLevels(d.Levels); levels != nil {
		grid = &cutGrid{levels: levels, fps: d.FrameRate}
	}

	duration := max(d.Duration, d.Words[d.To].End)
	keep, _ := buildIntervals(d.Words, removed, duration, settings, grid)
	plan := Plan{Keep: keep, SourceDuration: duration}

	return SnapToFrames(&plan, d.FrameRate).Keep
}

// TargetFrameRate is the constant frame rate of a render of the source (targetFrameRate): its own capped at
// MaxFrameRate.
func TargetFrameRate(info *ffmpeg.MediaInfo) ffmpeg.Rational {
	return targetFrameRate(info)
}

// AudioOffset is where the first audio sample of the source is in the filter graph (RenderOptions.Offset).
func AudioOffset(info *ffmpeg.MediaInfo) float64 {
	return audioOffset(info)
}

// SourceDuration is the length of the source on the timeline of the transcript (it starts at the first audio sample).
func SourceDuration(info *ffmpeg.MediaInfo) float64 {
	return sourceDuration(info)
}

// JunctionFade is the audio fade in and out of every kept fragment of a render, against clicks at the joints.
const JunctionFade = junctionFade

// Onsets finds where the sound of words starts by the level of the source (reel render shows a text from the voice,
// not from Whisper's start, which is off by tens of milliseconds both ways). Nil without the contrast of the levels:
// Start then gives Whisper's start.
type Onsets struct {
	levels *speechLevels
}

// NewOnsets prepares the levels; nil without levels or without the contrast between speech and silence.
func NewOnsets(l *ffmpeg.Levels) *Onsets {
	levels := newSpeechLevels(l)
	if levels == nil {
		return nil
	}

	return &Onsets{levels: levels}
}

// Start is where the sound of the word starts (speechStart): the start of the speech before Whisper's start, at most
// speechReach earlier and never before from (the end of the word before it, the start of its piece); a word Whisper
// started early, in the silence, starts at its first sound inside it.
func (o *Onsets) Start(w transcription.Word, from float64) float64 {
	if o == nil {
		return w.Start
	}

	return o.levels.speechStart(w.Start, innerStart(w), max(w.Start-speechReach, from))
}
