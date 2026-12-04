package roughcut

import (
	"math"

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
	// Speech tunes the threshold of speech (the reel tools: under it breaths and the room are silence).
	Speech SpeechOptions
	// LastInReel: the piece ends the reel — its last phrase keeps the tail of the end of the source (cutGrid.tail: the
	// decay, edgeTail after the sound), not the short tail of a joint (pieceTail).
	LastInReel bool
}

// CutSpan is the kept intervals of the piece, on the frame grid, in the order of the source: the start at the sound of
// its first word (pieceLead: the lead before it, never into a breath before it nor into the sound of the removed word
// before it — removedBorder), the end after the tail of the sound of its last word (pieceTail: by the sound, not by
// Whisper's end of the word; the tail of the end of the source for the last piece of the reel; never into the sound
// of the removed word after it), the pauses inside heard longer than
// MaxPause compressed to breathPause (cutGrid.pause between the words, compressSilences — every silence under the
// threshold of speech, inside the words Whisper stretched over it too). Without the contrast of the levels the
// margins around the words (defaultPadBefore, defaultPadAfter) are kept, and a longer pause is cut down to them. Nil
// for a piece out of the words.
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
	if levels := newSpeechLevelsWith(d.Levels, d.Speech); levels != nil {
		grid = &cutGrid{levels: levels, fps: d.FrameRate, pieces: true, reelEnd: d.LastInReel}
	}

	duration := max(d.Duration, d.Words[d.To].End)
	keep, _ := buildIntervals(d.Words, removed, duration, settings, grid)

	if grid != nil {
		keep = grid.compressSilences(keep, d.Words[d.From:d.To+1], settings.MaxPause)
	}

	plan := Plan{Keep: keep, SourceDuration: duration}

	return SnapToFrames(&plan, d.FrameRate).Keep
}

// compressSilences cuts every silence inside the kept intervals (windows under the threshold of speech between two
// windows of speech of the same interval, breaths under it included) heard longer than maxPause down to breathPause,
// as cutGrid.pause does between the words: the tail of the speech before it (with its ending) at the quietest frame
// tailMin..tailMax after it, the speech after it at least leadMin after the cut. Whisper stretches words over such
// silences (W1.6: a word of 1.4 s over 0.9 s of the room and a breath, a word started 0.6 s before its sound), so the
// pauses between the words do not find them. A silence holding a whole word heard over the ending level (said quietly,
// under the threshold) is kept.
func (g *cutGrid) compressSilences(keep []Interval, words []transcription.Word, maxPause float64) []Interval {
	out := make([]Interval, 0, len(keep))

	for _, iv := range keep {
		cur := iv

		for _, s := range g.levels.silences(iv) {
			if g.levels.holdsQuietWord(s, words) {
				continue
			}

			end, next, ok := g.silenceCut(s, maxPause)
			if !ok || end <= cur.Start+gridEpsilon {
				continue
			}

			out = append(out, Interval{Start: cur.Start, End: end})
			cur.Start = next
		}

		out = append(out, cur)
	}

	return roundIntervals(out)
}

// silenceCut is the cut [end, next) of a silence s heard longer than maxPause: ok false otherwise.
func (g *cutGrid) silenceCut(s Interval, maxPause float64) (end, next float64, ok bool) {
	heardEnd := g.levels.withEnding(s.Start, s.End, forward)
	heardStart := g.levels.withEnding(s.End, heardEnd, backward)

	if heardStart-heardEnd <= maxPause {
		return 0, 0, false
	}

	end = g.quietest(heardEnd+tailMin, heardEnd+tailMax, true)
	next = min(g.round(heardStart-(breathPause-(end-heardEnd))), g.floor(heardStart-leadMin))

	return end, next, next > end
}

// silences are the runs of windows under the threshold of speech inside iv with a window of speech of iv before and
// after them.
func (s *speechLevels) silences(iv Interval) []Interval {
	var (
		out         []Interval
		heard, open bool
		start       float64
	)

	for i := int(math.Ceil(iv.Start/s.window - gridEpsilon)); float64(i+1)*s.window <= iv.End+gridEpsilon; i++ {
		t := float64(i) * s.window
		if s.at(t+s.window/2) <= s.threshold {
			if heard && !open {
				start, open = t, true
			}

			continue
		}

		if open {
			out = append(out, Interval{Start: start, End: t})
		}

		heard, open = true, false
	}

	return out
}

// holdsQuietWord: a word lies wholly in the silence s and a window of it is over the ending level (a word said under
// the threshold of speech, not a hallucination of Whisper in the silence).
func (s *speechLevels) holdsQuietWord(silence Interval, words []transcription.Word) bool {
	for _, w := range words {
		if w.Start < silence.Start || w.End > silence.End {
			continue
		}

		for t := w.Start; t < w.End; t += s.window {
			if s.at(t) > s.ending {
				return true
			}
		}
	}

	return false
}

// MaxQuietEnding is how long a quiet ending of the speech (under the threshold of speech, over the rough cut's one —
// SpeechOptions) is kept after it: reel measure does not count it in a pause either.
const MaxQuietEnding = maxQuietEnding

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

// NewOnsets prepares the levels with the threshold of speech tuned by o; nil without levels or without the contrast
// between speech and silence.
func NewOnsets(l *ffmpeg.Levels, o SpeechOptions) *Onsets {
	levels := newSpeechLevelsWith(l, o)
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
