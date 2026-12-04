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
	// LastInReel: the piece ends the reel — its last phrase keeps the decay of the end of a rough cut (edgeTail after
	// its sound, pieceEnd), not the short tail of a joint (pieceTail).
	LastInReel bool
	// TightPauses: a pause is counted from the loud speech to the loud speech — the quiet endings around it (kept with
	// the speech, jointEnding) are a part of it — and compressed so that breathPause is left between the loud speech, or
	// the endings with tailMin and leadMin when they are longer (W2.3: the teaser of a reel, a pause of 0.3 s between
	// the loud speech with the endings on both sides of it was heard as 0.4–0.6 s and stretched the teaser).
	TightPauses bool
}

// CutSpan is the kept intervals of the piece, on the frame grid, in the order of the source: the start at the sound of
// its first word (pieceLead: the lead before it — a breath under the threshold of speech before it stays out — never
// into the sound of the removed word before it, removedBorder), the end after the tail of the sound of its last word
// (pieceEnd: by the sound, not by Whisper's end of the word; a short tail before a joint, the decay for the last
// piece of the reel; never into the sound of the removed word after it), the pauses inside heard longer than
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
		grid = &cutGrid{levels: levels, fps: d.FrameRate, pieces: true, reelEnd: d.LastInReel, tight: d.TightPauses}
	}

	duration := max(d.Duration, d.Words[d.To].End)
	keep, _ := buildIntervals(d.Words, removed, duration, settings, grid)

	if grid != nil {
		keep = grid.compressSilences(keep, d.Words[d.From:d.To+1], settings.MaxPause)
	}

	plan := Plan{Keep: keep, SourceDuration: duration}

	return SnapToFrames(&plan, d.FrameRate).Keep
}

// The bursts over the threshold of speech that are not speech (reel render and reel measure count them alike,
// HeardSpeech).
const (
	// MaxClick (windows): a burst this short between silences is a click.
	MaxClick = 2
	// BurstWordMargin (s): a burst that overlaps no word widened by it is a breath or a noise.
	BurstWordMargin = 0.05
)

// HeardSpeech marks the windows of speech among the windows over the threshold (over, window seconds each): a run of
// them is not speech when it is a click (at most MaxClick windows between silences) or, with inWord given, when
// inWord rejects it (a breath or a noise outside the words; the bounds are seconds from the first window). A run
// within speechHole of the speech before or after it (the release or the burst of a stop) stays speech.
func HeardSpeech(over []bool, window float64, inWord func(from, to float64) bool) []bool {
	runs := overRuns(over)
	keep := make([]bool, len(runs))

	for k, r := range runs {
		click := r[1]-r[0] <= MaxClick && r[0] > 0 && r[1] < len(over)
		keep[k] = !click && (inWord == nil || inWord(float64(r[0])*window, float64(r[1])*window))
	}

	keepNearSpeech(runs, keep, window)

	out := make([]bool, len(over))

	for k, r := range runs {
		for i := r[0]; i < r[1] && keep[k]; i++ {
			out[i] = true
		}
	}

	return out
}

// keepNearSpeech keeps the runs within speechHole after or before a kept one (the release or the burst of a stop).
func keepNearSpeech(runs [][2]int, keep []bool, window float64) {
	near := func(gap int) bool { return float64(gap)*window <= speechHole+gridEpsilon }

	for k, lastEnd := 0, -1; k < len(runs); k++ {
		keep[k] = keep[k] || (lastEnd >= 0 && near(runs[k][0]-lastEnd))
		if keep[k] {
			lastEnd = runs[k][1]
		}
	}

	for k, nextStart := len(runs)-1, -1; k >= 0; k-- {
		keep[k] = keep[k] || (nextStart >= 0 && near(nextStart-runs[k][1]))
		if keep[k] {
			nextStart = runs[k][0]
		}
	}
}

// overRuns are the bounds [i, j) of the runs of true windows.
func overRuns(over []bool) [][2]int {
	var runs [][2]int

	for i := 0; i < len(over); {
		if !over[i] {
			i++

			continue
		}

		j := i
		for j < len(over) && over[j] {
			j++
		}

		runs = append(runs, [2]int{i, j})
		i = j
	}

	return runs
}

// compressSilences cuts every silence inside the kept intervals (windows under the threshold of speech between two
// windows of speech of the same interval — HeardSpeech: clicks and bursts outside the words are silence too —
// breaths under it included) heard longer than maxPause down to breathPause, as cutGrid.pause does between the words:
// the tail of the speech before it (with its ending) at the quietest frame tailMin..tailMax after it, the speech after
// it at least leadMin after the cut. Whisper stretches words over such silences (W1.6: a word of 1.4 s over 0.9 s of
// the room and a breath, a word started 0.6 s before its sound), so the pauses between the words do not find them. A
// word said quietly (quietWords: under the threshold, over the ending level) stays: the silence on each side of it is
// compressed on its own.
func (g *cutGrid) compressSilences(keep []Interval, words []transcription.Word, maxPause float64) []Interval {
	out := make([]Interval, 0, len(keep))

	for _, iv := range keep {
		cur := iv

		for _, silence := range g.levels.silences(iv, words) {
			for _, part := range g.levels.aroundQuietWords(silence, words) {
				end, next, ok := g.silenceCut(part, maxPause)
				if !ok || end <= cur.Start+gridEpsilon {
					continue
				}

				out = append(out, Interval{Start: cur.Start, End: end})
				cur.Start = next
			}
		}

		out = append(out, cur)
	}

	return roundIntervals(out)
}

// silenceCut is the cut [end, next) of a silence s heard longer than maxPause (without the quiet endings of the speech
// on its sides; with them — from the loud speech — with tight): ok false otherwise.
func (g *cutGrid) silenceCut(s Interval, maxPause float64) (end, next float64, ok bool) {
	ending := g.levels.withEnding
	if g.pieces {
		// The quiet ending after a closure stays with the speech inside a piece of a reel too (jointEnding, W2.2).
		ending = g.levels.jointEnding
	}

	heardEnd := ending(s.Start, s.End, forward)
	heardStart := ending(s.End, heardEnd, backward)

	loudEnd, loudStart := heardEnd, heardStart
	if g.tight {
		// The silence runs from the loud speech to the loud speech: the endings are a part of the pause.
		loudEnd, loudStart = s.Start, s.End
	}

	if loudStart-loudEnd <= maxPause {
		return 0, 0, false
	}

	end = g.quietest(heardEnd+tailMin, heardEnd+tailMax, true)
	next = min(g.round(loudStart-(breathPause-(end-loudEnd))), g.floor(heardStart-leadMin))

	return end, next, next > end
}

// silences are the runs of windows that are not speech (HeardSpeech over the words of the piece) inside iv with a
// window of speech of iv before and after them.
func (s *speechLevels) silences(iv Interval, words []transcription.Word) []Interval {
	first := int(math.Ceil(iv.Start/s.window - gridEpsilon))

	var over []bool
	for i := first; float64(i+1)*s.window <= iv.End+gridEpsilon; i++ {
		over = append(over, s.at((float64(i)+midWindow)*s.window) > s.threshold)
	}

	base := float64(first) * s.window
	speech := HeardSpeech(over, s.window, func(from, to float64) bool {
		return overlapsWord(base+from, base+to, words)
	})

	var (
		out         []Interval
		heard, open bool
		start       float64
	)

	for k, sp := range speech {
		t := base + float64(k)*s.window
		if !sp {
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

// midWindow: the middle of a window, in windows.
const midWindow = 0.5

// overlapsWord: [from, to] overlaps a word widened by BurstWordMargin.
func overlapsWord(from, to float64, words []transcription.Word) bool {
	for _, w := range words {
		if w.Start-BurstWordMargin < to && w.End+BurstWordMargin > from {
			return true
		}
	}

	return false
}

// aroundQuietWords are the parts of the silence on the sides of the words said quietly in it (quietWord); the silence
// itself without them.
func (s *speechLevels) aroundQuietWords(silence Interval, words []transcription.Word) []Interval {
	out := make([]Interval, 0, 1)
	from := silence.Start

	for _, w := range words {
		if !s.quietWord(silence, w) {
			continue
		}

		if start := max(w.Start, silence.Start); start > from+gridEpsilon {
			out = append(out, Interval{Start: from, End: start})
		}

		from = max(from, min(w.End, silence.End))
	}

	if silence.End > from+gridEpsilon {
		out = append(out, Interval{Start: from, End: silence.End})
	}

	return out
}

// quietWord: w is said quietly in the silence — its middle is in it, at least minWordSound of its windows there are
// over the ending level (not a hallucination of Whisper in the room) and its windows over the threshold of speech
// (Whisper's edges of it may lie in the speech around the silence) are fewer than them: a loud word Whisper stretched
// over a breath in the silence is not quiet.
func (s *speechLevels) quietWord(silence Interval, w transcription.Word) bool {
	if middle := wordMiddle(w); middle < silence.Start || middle > silence.End {
		return false
	}

	quiet := s.windowsOver(max(w.Start, silence.Start), min(w.End, silence.End), s.ending)

	return quiet >= minWordSound-gridEpsilon && quiet > s.windowsOver(w.Start, w.End, s.threshold)
}

// windowsOver is how long the windows of [from, to) over level last, s.
func (s *speechLevels) windowsOver(from, to, level float64) float64 {
	heard := 0.0

	for t := math.Floor(from/s.window+gridEpsilon) * s.window; t < to-gridEpsilon; t += s.window {
		if s.at(t+s.window*midWindow) > level {
			heard += s.window
		}
	}

	return heard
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
