package roughcut

import (
	"math"
	"slices"
	"sort"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// Cut points by the sound (T3.19b). Whisper's word times are off by tens of milliseconds both ways, and the endings of
// Russian words are often «eaten» (their time ends before the sound does): margins of a fixed length around the words
// clip phrases or leave long silences. With the level of the source sound (RMS in 10 ms windows, ffmpeg.Levels) the
// speech is found around the words: a pause is cut where it is really silent, at its quietest frame, down to a short
// breath, and a phrase keeps its tail.
const (
	// speechReach: the sound of a word is looked for this far past Whisper's edge of it (a late start, an eaten end).
	speechReach = 0.3
	// wordInnerReach: Whisper also stretches a word into the silence around it (an end late by 0.3–0.35 s, a start
	// early by 0.3 s were measured on the trainer's videos): the silence is looked for this far inside the word, but
	// minWordSound of its sound is always left (a short word stretched by more than its length).
	wordInnerReach = 0.4
	minWordSound   = 0.08
	// silenceAboveFloor: inside a word only the windows at most this far over the floor are silence (half of
	// minSpeechAboveFloor); a quieter ending between it and the threshold of speech is kept.
	silenceAboveFloor = minSpeechAboveFloor / 2
	// maxQuietEnding: a quiet ending (under the threshold of speech, over the silence) is at most this long after the
	// last window of speech of a word; a longer quiet stretch inside a word Whisper stretched is the room or a breath.
	maxQuietEnding = 0.15
	// speechHole: a quieter stretch this short inside the sound (the closure of a stop: «т», «к», «п») does not end it.
	speechHole = 0.12
	// minBorderQuiet: windows of a quiet stretch between removed and kept words (removedBorder); one is a dip.
	minBorderQuiet = 2
	// breathPause is the silence a pause is compressed to (the tail of one phrase and the lead of the next), so the
	// phrases do not run together: 0.15 s, ± half a frame of the grid the cut points stand on (0.13–0.17 s at 30 fps).
	breathPause = 0.15
	// The tail of a phrase is cut tailMin..tailMax after its sound ends (its decay and the room), at the quietest frame
	// of it, the latest of equals; the next phrase starts at least leadMin after its silence.
	tailMin = 0.06
	tailMax = 0.10
	leadMin = 0.04
	// edgeTail is kept after the last sound of the reel.
	edgeTail = 0.15
	// The threshold of speech: speechShareOfRange of the way from the noise floor (the 10th percentile of the windows)
	// to the loud speech (the 95th), at least minSpeechAboveFloor above the floor. Breaths and room noise stay under
	// it, the fricative endings («с», «ш») above. Without minLevelContrast between the two the sound tells nothing
	// (music, constant noise, a tone) and the margins around the words are used.
	floorPercentile     = 0.10
	loudPercentile      = 0.95
	speechShareOfRange  = 0.4
	minSpeechAboveFloor = 10.0
	minLevelContrast    = 15.0
	// Digital silence: windows at audibleLevel and under are not heard (the floor of 16-bit sound is about -96 dBFS);
	// the floor is taken from the audible windows when they are at least minAudibleShare of the sound and minFloorDepth
	// under the loud speech (room noise is 40–50 dB under it, the quiet speech 15–25), otherwise it is not under
	// digitalFloor.
	audibleLevel    = -100.0
	digitalFloor    = -90.0
	minAudibleShare = 0.2
	minFloorDepth   = 30.0
	// silentLevel: a window of digital silence (-inf dBFS).
	silentLevel = -120.0
	gridEpsilon = 1e-6
)

// speechLevels is the sound level of the source on the transcript's timeline, with the threshold of speech.
type speechLevels struct {
	window    float64
	db        []float64
	threshold float64
	// ending: windows over it right after the speech (under the threshold) are its ending — a fricative, a decay — kept
	// up to maxQuietEnding (withEnding). The rough cut's threshold; the reel tools raise the threshold over it
	// (SpeechOptions), so a quiet ending is not cut off with the breaths.
	ending float64
	// silence: a word edge is moved inside the word only over windows at or under it (silenceAboveFloor over the
	// floor), so a quiet ending under the threshold of speech (a fricative) stays.
	silence float64
}

// levelStats are the noise floor and the loud speech (the loudPercentile of the windows) of the sound, dBFS; ok false
// without levels. A gate or a phone can put digital silence (-inf) into the pauses; when it is more than
// floorPercentile of the windows it would be the floor, and the threshold would fall under the room noise of the other
// pauses (they would sound like speech and stay). So the floor is the floorPercentile of the audible windows (above
// audibleLevel) when they are at least minAudibleShare of all and their floor is at least minFloorDepth under the loud
// speech (not the quiet speech of a sound whose pauses are all digital silence); otherwise the floorPercentile of all
// the windows, not under digitalFloor.
func levelStats(l *ffmpeg.Levels) (floor, loud float64, ok bool) {
	if l == nil || l.Window <= 0 || len(l.DB) == 0 {
		return 0, 0, false
	}

	sorted := slices.Clone(l.DB)
	slices.Sort(sorted)
	loud = percentile(sorted, loudPercentile)

	audible := sorted[sort.SearchFloat64s(sorted, math.Nextafter(audibleLevel, math.Inf(1))):]
	if float64(len(audible)) >= float64(len(sorted))*minAudibleShare {
		if f := percentile(audible, floorPercentile); loud-f >= minFloorDepth {
			return f, loud, true
		}
	}

	return max(percentile(sorted, floorPercentile), digitalFloor), loud, true
}

// percentile is the p-th share of sorted (not empty) levels.
func percentile(sorted []float64, p float64) float64 {
	return sorted[int(float64(len(sorted)-1)*p)]
}

// speechThreshold is the level speech is above: speechShareOfRange of the way from the floor to the loud speech, at
// least minSpeechAboveFloor above the floor.
func speechThreshold(floor, loud float64) float64 {
	return floor + max(minSpeechAboveFloor, (loud-floor)*speechShareOfRange)
}

// SpeechOptions tune the threshold of speech for the reel tools (W1.6); the zero value is the rough cut's threshold.
type SpeechOptions struct {
	// BelowLoud > 0: the threshold is at least this many dB under the loud speech. On a clean source (the floor 60 dB
	// under the speech) the share of the range puts the threshold 35–40 dB under the speech, where breaths and the room
	// between the phrases (15–35 dB under it) are heard as speech: they stay in the tails and the pauses. The windows
	// between the rough cut's threshold and this one right after the speech are its ending (speechLevels.ending).
	BelowLoud float64
}

// Threshold is the threshold of speech of a sound with the noise floor and the loud speech, dBFS.
func (o SpeechOptions) Threshold(floor, loud float64) float64 {
	base := speechThreshold(floor, loud)
	if o.BelowLoud <= 0 {
		return base
	}

	return max(base, loud-o.BelowLoud)
}

// LevelStats is levelStats for the reel tools (internal/reel, levels.json): the noise floor and the loud speech of
// the sound, dBFS; ok false without levels.
func LevelStats(l *ffmpeg.Levels) (floor, loud float64, ok bool) {
	return levelStats(l)
}

// SpeechThreshold is speechThreshold for the reel tools: the level speech is above, dBFS.
func SpeechThreshold(floor, loud float64) float64 {
	return speechThreshold(floor, loud)
}

// HasLevelContrast reports whether the sound tells speech from silence (minLevelContrast between the floor and the
// loud speech): the cut uses the levels only then.
func HasLevelContrast(floor, loud float64) bool {
	return loud-floor >= minLevelContrast
}

// newSpeechLevelsWith prepares the levels for the cut with the threshold of speech tuned by o; nil without levels or
// when the sound has no contrast between speech and silence.
func newSpeechLevelsWith(l *ffmpeg.Levels, o SpeechOptions) *speechLevels {
	floor, loud, ok := levelStats(l)
	if !ok || loud-floor < minLevelContrast {
		return nil
	}

	return &speechLevels{
		window: l.Window, db: l.DB, threshold: o.Threshold(floor, loud), ending: speechThreshold(floor, loud),
		silence: floor + silenceAboveFloor,
	}
}

// at is the level of the window holding t; silence outside the sound.
func (s *speechLevels) at(t float64) float64 {
	i := int(math.Floor(t / s.window))
	if i < 0 || i >= len(s.db) {
		return silentLevel
	}

	return s.db[i]
}

// around is the louder of the windows on both sides of t: the level a cut at t goes through.
func (s *speechLevels) around(t float64) float64 {
	return max(s.at(t-s.window/2), s.at(t+s.window/2))
}

// speechStart is where the sound of a word starting at to (by Whisper) really starts: the start of the first window
// above the threshold before it without a hole longer than speechHole, at least limit. When nothing is heard at or
// before to (Whisper started the word early, in the silence), the start is at the first window above the silence level
// inside the word, not after inner (to when the word must not be shortened), and at most maxQuietEnding before the
// first window of speech inside the word (silentEdge).
func (s *speechLevels) speechStart(to, inner, limit float64) float64 {
	return s.heardEdge(to, inner, limit, backward, maxQuietEnding)
}

// cutSpeechEnd and cutSpeechStart are the heard edges of a word (heardEdge) at a joint around removed words (cutGrid.around): a
// long quiet stretch inside the word is cut off right at its speech — the tail and the lead of the joint are added
// after it, and a removed piece leaves no pause of its own to hide the room in.
func (s *speechLevels) cutSpeechEnd(from, inner, limit float64) float64 {
	return s.heardEdge(from, inner, limit, forward, 0)
}

func (s *speechLevels) cutSpeechStart(to, inner, limit float64) float64 {
	return s.heardEdge(to, inner, limit, backward, 0)
}

// Directions of heardEdge: out of a word past its end, or back past its start.
const (
	forward  = 1.0
	backward = -1.0
)

// jointSpeechEnd and jointSpeechStart are cutSpeechEnd and cutSpeechStart at the edge of a piece of a reel
// (pieceTail, pieceLead): the quiet ending of the word is held over a short hole (jointEnding, W2.2), also past
// Whisper's edge of a word whose ending starts inside it (silentEdge keeps the edge then).
func (s *speechLevels) jointSpeechEnd(from, inner, limit float64) float64 {
	return s.jointEdge(from, inner, limit, forward)
}

func (s *speechLevels) jointSpeechStart(to, inner, limit float64) float64 {
	return s.jointEdge(to, inner, limit, backward)
}

// jointEdge is heardEdge of a word edge with the held ending (d: forward — the end, backward — the start), or the
// held ending counted from the last window of speech inside the word (back to inner) when it reaches farther: silentEdge
// keeps Whisper's edge when the word ends quietly inside it, and the ending goes on past it.
func (s *speechLevels) jointEdge(edge, inner, limit, d float64) float64 {
	heard := s.heardEdgeWith(edge, inner, limit, d, 0, true)
	speech := heard

	for d*(speech-inner) > gridEpsilon && s.at(speech-d*s.window/2) <= s.threshold {
		speech -= d * s.window
	}

	if s.at(speech-d*s.window/2) <= s.threshold {
		return heard
	}

	return d * max(d*heard, d*s.jointEnding(speech, limit, d))
}

// heardEdge is the end (d forward) or speechStart (d backward) of the sound of a word edge: times are mirrored by d, so «later»
// is d*t > d*u for both. quietKeep is passed to silentEdge.
func (s *speechLevels) heardEdge(edge, inner, limit, d, quietKeep float64) float64 {
	return s.heardEdgeWith(edge, inner, limit, d, quietKeep, false)
}

// heardEdgeWith is heardEdge with the ending of the speech held over a short hole (held: jointEnding) or not
// (withEnding).
func (s *speechLevels) heardEdgeWith(edge, inner, limit, d, quietKeep float64, held bool) float64 {
	first := d * math.Floor(d*edge/s.window) * s.window // the grid point at or before the edge, looking out
	last := edge

scan:
	for t := first; d*t < d*limit; t += d * s.window {
		switch {
		case s.at(t+d*s.window/2) > s.threshold:
			last = d * max(d*last, min(d*(t+d*s.window), d*limit))
		case d*(t-last) >= speechHole:
			break scan
		}
	}

	if d*last > d*edge || d*inner >= d*edge {
		return s.endingOf(last, limit, d, held)
	}

	return s.silentEdge(edge, inner, first, d, quietKeep, held)
}

// endingOf is jointEnding when held, withEnding otherwise.
func (s *speechLevels) endingOf(t, limit, d float64, held bool) float64 {
	if held {
		return s.jointEnding(t, limit, d)
	}

	return s.withEnding(t, limit, d)
}

// The quiet ending at a joint of a reel (W2.2, the live run on 04.12): a word ending in «х» — the vowel ends, a closure of
// 40 ms at -60…-80 dB, then «х» for 220 ms at -51 dB, over the ending level (-56.9) and under the threshold of speech
// (-41): withEnding stops at the closure and the tail of the joint cut «х» off.
const (
	// JointEndingHole: a quieter stretch this short (windows at or under the ending level) between the sound of a word
	// and its quiet ending does not end it (the closure before a final fricative).
	JointEndingHole = 0.06
	// MaxJointEnding: the quiet ending held over the holes is at most this long after the sound of the word.
	MaxJointEnding = 0.3
)

// JointEnding is how many windows of db (window seconds each), counting from i (the first window past the speech,
// going by step: 1 out of the end of a word, -1 back out of its start) are the quiet ending of the speech at a joint:
// the windows over ending, at most maxQuietEnding of them right after the speech (as withEnding), and after a hole of
// at most JointEndingHole of windows at or under it up to MaxJointEnding in all; 0 — none. reel render (pieceTail,
// pieceLead) and reel measure (the pauses) count it alike.
func JointEnding(db []float64, window, ending float64, i, step int) int {
	if window <= 0 {
		return 0
	}

	most := int(math.Round(MaxJointEnding / window))
	plain := int(math.Round(maxQuietEnding / window))
	hole := int(math.Round(JointEndingHole / window))
	n, run, held := 0, 0, false

	for k := range most {
		j := i + step*k
		if j < 0 || j >= len(db) || (!held && k >= plain) {
			break
		}

		if db[j] > ending {
			n, held, run = k+1, held || run > 0, 0

			continue
		}

		run++
		if run > hole {
			break
		}
	}

	return n
}

// jointEnding is the edge of the speech at t (looking out by d) moved over its quiet ending at a joint (JointEnding),
// never past limit; t itself when the threshold is the ending level (the rough cut).
func (s *speechLevels) jointEnding(t, limit, d float64) float64 {
	if s.ending >= s.threshold {
		return t
	}

	first := int(math.Floor(t/s.window + gridEpsilon))
	if d < 0 {
		first = int(math.Ceil(t/s.window-gridEpsilon)) - 1
	}

	n := JointEnding(s.db, s.window, s.ending, first, int(d))
	out := t + d*float64(n)*s.window

	return d * max(min(d*out, d*limit), d*t)
}

// withEnding is the edge of the speech at t (looking out by d) moved over its ending: the windows past it louder than
// the ending level, at most maxQuietEnding of them, never past limit. t itself when the threshold is the ending level
// (the rough cut: the windows past the speech are under it).
func (s *speechLevels) withEnding(t, limit, d float64) float64 {
	if s.ending >= s.threshold {
		return t
	}

	out := t

	for u := t; d*(u-t) < maxQuietEnding-gridEpsilon && d*(limit-u) > gridEpsilon; u += d * s.window {
		if s.at(u+d*s.window/2) <= s.ending {
			break
		}

		out = d * min(d*(u+d*s.window), d*limit)
	}

	return out
}

// silentEdge is heardEdge of a word edge with nothing heard at it or past it: the edge goes back inside the word to the
// last window above the silence level (a quiet ending — a fricative, a decay — stays), to inner if the word is silent
// all the way there. A quiet stretch longer than maxQuietEnding after the last window of speech inside the word is not
// an ending but the room or a breath Whisper stretched the word over (T3.26: «a late end by 0.8 s over the room noise»
// left 0.9 s of silence at a joint): the edge goes back to quietKeep after the speech (and its ending, withEnding)
// then. A word with no window of speech down to inner (said quietly all through) keeps its quiet edge. first is the
// grid point at or before the edge, looking out.
func (s *speechLevels) silentEdge(edge, inner, first, d, quietKeep float64, held bool) float64 {
	clamp := func(t float64) float64 { return d * max(min(d*t, d*edge), d*inner) }
	quiet, quietFound := inner, false

	for t := first; d*(t+d*s.window) >= d*inner-gridEpsilon; t -= d * s.window {
		level := s.at(t + d*s.window/2)

		if !quietFound && level > s.silence {
			quiet, quietFound = clamp(t+d*s.window), true
		}

		if level <= s.threshold {
			continue
		}

		if spoken := clamp(t + d*s.window); d*(quiet-spoken) > maxQuietEnding+gridEpsilon {
			return clamp(s.endingOf(spoken, edge, d, held) + d*quietKeep)
		}

		return quiet
	}

	return quiet
}

// innerEnd is how far inside a word its end may be moved by the sound: minWordSound after its start, and not more
// than wordInnerReach before Whisper's end.
func innerEnd(w transcription.Word) float64 {
	return max(w.Start+minWordSound, w.End-wordInnerReach)
}

// innerStart is how far inside a word its start may be moved by the sound: minWordSound before its end, and not more
// than wordInnerReach after Whisper's start.
func innerStart(w transcription.Word) float64 {
	return min(w.End-minWordSound, w.Start+wordInnerReach)
}

// wordMiddle is the middle of a word: a cut around removed words never passes it unless the silence is long (around).
func wordMiddle(w transcription.Word) float64 {
	return (w.Start + w.End) / 2
}

// cutGrid places cut points on the frame grid of the render (k/fps), so the frame snapping does not move them.
type cutGrid struct {
	levels *speechLevels
	fps    float64
	// reelEnd: the piece ends the reel, its end decays as the end of a rough cut (pieceEnd), not a joint (pieceTail).
	reelEnd bool
	// tight: the pauses are counted from the loud speech, the quiet endings in them (SpanData.TightPauses).
	tight bool
}

func (g *cutGrid) floor(t float64) float64 {
	if g.fps <= 0 {
		return t
	}

	return math.Floor(t*g.fps+gridEpsilon) / g.fps
}

func (g *cutGrid) ceil(t float64) float64 {
	if g.fps <= 0 {
		return t
	}

	return math.Ceil(t*g.fps-gridEpsilon) / g.fps
}

func (g *cutGrid) round(t float64) float64 {
	if g.fps <= 0 {
		return t
	}

	return math.Round(t*g.fps) / g.fps
}

// quietest is the point of the grid within [from, to] where the sound is the quietest: the earliest of equals, the
// latest with latest set; the grid point nearest to the middle when there is none in it.
func (g *cutGrid) quietest(from, to float64, latest bool) float64 {
	step := 1 / g.fps
	if g.fps <= 0 {
		step = g.levels.window
	}

	best, level := g.ceil(from), math.Inf(1)

	for t := g.ceil(from); t <= to+gridEpsilon; t += step {
		l := g.levels.around(t)
		if l < level || (latest && l == level) {
			best, level = t, l
		}
	}

	if math.IsInf(level, 1) {
		return g.round((from + to) / 2)
	}

	return best
}

// pause is the cut of the silence between a kept word prev and the next kept one w, with nothing removed between
// them: none (ok false) if the silence actually heard (with tight: from the loud speech, the quiet endings in it) is
// not longer than maxPause. Whisper's edges may lie in the
// silence (a stretched end or an early start): the silence is measured from the sound, inside the words too.
// The tail of the first phrase ends at the quietest frame tailMin..tailMax after its sound, the next phrase starts so
// that breathPause of silence is left in all (at least leadMin before its sound).
func (g *cutGrid) pause(prev, w transcription.Word, maxPause float64) (end, next float64, ok bool) {
	heardEnd, heardStart, keepEnd, keepStart := g.pauseEdges(prev, w)

	loudEnd, loudStart := heardEnd, heardStart
	if g.tight {
		// The pause runs from the loud speech to the loud speech: the quiet endings are a part of it (TightPauses).
		loudEnd = g.levels.loudEdge(heardEnd, prev.Start+minWordSound, forward)
		loudStart = g.levels.loudEdge(heardStart, w.End-minWordSound, backward)
	}

	if loudStart-loudEnd <= maxPause {
		return 0, 0, false
	}

	end = max(g.quietest(heardEnd+tailMin, heardEnd+tailMax, true), g.ceil(keepEnd))
	next = min(g.round(loudStart-(breathPause-(end-loudEnd))), g.floor(heardStart-leadMin), g.floor(keepStart))

	return end, next, next > end
}

// loudEdge is the edge of the speech at edge (looking out by d) moved back over its quiet ending to the last window
// above the threshold of speech, not past inner.
func (s *speechLevels) loudEdge(edge, inner, d float64) float64 {
	for d*(edge-inner) > gridEpsilon && s.at(edge-d*s.window/2) <= s.threshold {
		edge -= d * s.window
	}

	return edge
}

// pauseEdges are where the sound of prev ends and that of w starts around the pause between them, and how far the cut
// may go into them. In the pieces of a reel the layout gives a word to the nearest kept interval, so the edges are
// looked for down to minWordSound of the words (Whisper stretches a word over a whole pause) and out to the other
// word, right at the speech and its ending (cutSpeechEnd, cutSpeechStart).
func (g *cutGrid) pauseEdges(prev, w transcription.Word) (heardEnd, heardStart, keepEnd, keepStart float64) {
	prevEnd, nextStart := prev.End, w.Start

	// Whisper's edges are off both ways: the speech is followed to the other word, not to the middle between them.
	// The quiet ending after a closure is the word's (jointEnding, W2.2), as at the edges of the piece.
	heardEnd = g.levels.jointSpeechEnd(prevEnd, prev.Start+minWordSound, min(prevEnd+speechReach, max(nextStart, prevEnd)))
	heardStart = g.levels.jointSpeechStart(nextStart, w.End-minWordSound, max(nextStart-speechReach, heardEnd))

	return heardEnd, heardStart, prev.Start, w.End
}

// around is the cut between a kept word prev and the next kept one w when the words removed between them span
// [removedStart, removedEnd]: the tail as at a pause (the edges inside the words too), the start of the next word at
// its quietest frame between the margin and leadMin before its sound, never into the removed words nor past the
// middles of the kept ones. Too little silence left is made up to breathPause: the next word starts earlier (not
// before removedEnd), then the tail ends later (not after removedStart).
//
// Before and after a long removed piece Whisper often stretches the kept words far into its silence (an end late by a
// second, a start early by half of one): their middles and wordInnerReach then leave that silence in the reel (T3.22:
// a hole of 1.3 s at the joint of a cut retake). When more than MaxPause of silence would be heard, the edges are
// looked for down to minWordSound of each word and the cut may pass its middle in the silence.
//
// The removed words end where their sound ends (removedBorder), not where Whisper says (T3.30): a removed word whose
// sound starts before its time leaves no piece of itself in the tail, one whose sound goes on after its end none at
// the start of the next piece.
func (g *cutGrid) around(prev, w transcription.Word, removedStart, removedEnd float64, s Settings) (end, next float64) {
	j := jointAround{
		prev: prev, w: w,
		removedStart: g.levels.removedBorder(removedStart, prev.End, backward),
		removedEnd:   g.levels.removedBorder(removedEnd, w.Start, forward),
	}

	end, next = g.aroundBy(&j, s, innerEnd(prev), innerStart(w), wordMiddle(prev), wordMiddle(w))

	soundEnd := g.levels.cutSpeechEnd(prev.End, prev.Start+minWordSound, min(prev.End+s.PadAfter, j.removedStart))
	soundStart := g.levels.cutSpeechStart(w.Start, w.End-minWordSound, max(w.Start-s.PadBefore, j.removedEnd))

	if (end-soundEnd)+(soundStart-next) <= s.MaxPause+gridEpsilon {
		return end, next
	}

	return g.aroundBy(&j, s, prev.Start+minWordSound, w.End-minWordSound,
		min(wordMiddle(prev), soundEnd), max(wordMiddle(w), soundStart))
}

// jointAround is a joint of two kept words with removed words between them.
type jointAround struct {
	prev, w                  transcription.Word
	removedStart, removedEnd float64
}

// aroundBy is around with the edges of the words looked for down to innerPrev (the end of prev) and innerNext (the
// start of w), and the cut not before keepEnd in prev nor after keepStart in w.
func (g *cutGrid) aroundBy(
	j *jointAround,
	s Settings,
	innerPrev, innerNext, keepEnd, keepStart float64,
) (end, next float64) {
	prevEnd, nextStart := j.prev.End, j.w.Start
	latestEnd, earliestNext := max(g.floor(j.removedStart), prevEnd), min(g.ceil(j.removedEnd), nextStart)
	heardEnd := g.levels.cutSpeechEnd(prevEnd, innerPrev, min(prevEnd+s.PadAfter, j.removedStart))
	heardStart := g.levels.cutSpeechStart(nextStart, innerNext, max(nextStart-s.PadBefore, j.removedEnd))

	end = g.quietest(min(heardEnd+tailMin, latestEnd), min(heardEnd+tailMax, latestEnd), true)
	next = g.quietest(max(heardStart-s.PadBefore, earliestNext), max(heardStart-leadMin, earliestNext), false)
	end, next = max(end, g.ceil(keepEnd)), min(next, g.floor(keepStart))

	if short := breathPause - (end - heardEnd) - (heardStart - next); short > 0 {
		next = max(g.floor(next-short), earliestNext)
	}

	if short := breathPause - (end - heardEnd) - (heardStart - next); short > 0 {
		end = min(g.ceil(end+short), latestEnd)
	}

	return end, next
}

// removedBorder is where the sound of removed words really stops on the side of a kept word (T3.30). edge is Whisper's
// edge of the removed words (the start of the first, the end of the last), limit Whisper's edge of the kept word next
// to them, d the direction from the removed words to it (backward: the kept word is before them). Whisper is off by
// tens of milliseconds: a removed word may sound up to 0.1 s before its start (live checks 4 and 5: a cut piece of the
// next phrase at the end of a piece) or after its end (20 ms of its sound at the start of the next piece), and the
// sound of the joint is then taken for the kept word's. The border is the edge when the window past it is quiet (at or
// under the threshold of speech); otherwise the removed side of the first quiet stretch longer than speechHole (the
// closure of a stop inside the removed word does not end it), failing that of the quiet stretch of at least
// minBorderQuiet nearest to the removed words (a farther one may be the closure of a stop in the kept word's ending),
// failing that — the sound unbroken to the kept word — the middle of its quietest window. It is never past limit: the
// kept word keeps all Whisper gives it.
func (s *speechLevels) removedBorder(edge, limit, d float64) float64 {
	half := d * s.window / 2
	if d*(limit-edge) <= 0 || s.at(edge+half) <= s.threshold {
		return edge
	}

	var (
		runStart, run        float64
		nearest              = math.NaN()
		quietest, quietestAt = math.Inf(1), edge
	)

	for t := edge; d*(limit-t) > gridEpsilon; t += d * s.window {
		level := s.at(t + half)
		if level > s.threshold {
			if level < quietest {
				quietest, quietestAt = level, d*min(d*(t+half), d*limit)
			}

			run = 0

			continue
		}

		if run == 0 {
			runStart = t
		}

		run += s.window
		if run > speechHole+gridEpsilon {
			return runStart
		}

		if math.IsNaN(nearest) && run > minBorderQuiet*s.window-gridEpsilon {
			nearest = runStart
		}
	}

	if !math.IsNaN(nearest) {
		return nearest
	}

	return quietestAt
}

// pieceLead is the start of a piece of a reel (CutSpan) before its first word w, not before from (the border of the
// removed word before it, the source start), as the next word at a joint around removed words: at the quietest frame
// padBefore..leadMin before the sound of the word, found inside the word too (Whisper started it early, in the silence
// or in a breath), never before from. A breath before the word under the threshold of speech stays out of the piece
// unless it is within padBefore of the sound (W1.6: a piece started in the middle of a breath, its sound switched on
// from the digital silence of the joint); one over the threshold is speech. A quiet start over the ending level right
// before the sound, also across a short hole, is its part (jointEnding, W2.2).
func (g *cutGrid) pieceLead(w transcription.Word, from, padBefore float64) float64 {
	heard := g.levels.jointSpeechStart(w.Start, w.End-minWordSound, max(w.Start-speechReach, from))
	start := g.quietest(max(heard-padBefore, from), max(heard-leadMin, from), false)

	return max(min(start, heard), from, 0)
}

// pieceTail is the end of a piece of a reel after its last word prev, not after to (the border of the removed word
// after it), as the tail at a joint around removed words: the quietest frame tailMin..tailMax after the sound of the
// word (with its ending, held over a short closure — jointEnding, W2.2), found inside the word too (Whisper stretched
// it into the silence or a breath after it). The silence and the breath before the removed continuation stay out of
// the piece (W1.6: 0.7 s of the stretched last word at a joint).
func (g *cutGrid) pieceTail(prev transcription.Word, to float64) float64 {
	heard := g.levels.jointSpeechEnd(prev.End, prev.Start+minWordSound, min(prev.End+speechReach, to))
	end := g.quietest(min(heard+tailMin, to), min(heard+tailMax, to), true)

	return min(max(end, heard), to)
}

// pieceEnd is the end of a piece of a reel after its last word prev, not after to: pieceTail before a joint (another
// part follows it in the reel — also a piece that ends the source, a teaser from its end), edgeTail after the sound
// of the word (with its ending; not Whisper's end, which may be stretched over the room and a breath) for the last
// part of the reel, so its last phrase decays as at the end of a rough cut.
func (g *cutGrid) pieceEnd(prev transcription.Word, to float64) float64 {
	if !g.reelEnd {
		return g.pieceTail(prev, to)
	}

	heard := g.levels.cutSpeechEnd(prev.End, prev.Start+minWordSound, min(prev.End+speechReach, to))

	return min(max(g.ceil(heard+edgeTail), heard), to)
}
