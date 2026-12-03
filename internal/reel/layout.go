package reel

import (
	"errors"
	"fmt"
	"math"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/roughcut"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// The mechanics of reel render (W1.2): where a piece of cut.json starts and ends in the source and how long its pauses
// are is decided by the sound (roughcut.CutSpan), never what is in it.
const (
	// PauseLimit: a pause inside a piece heard longer than this is compressed to a breath (about 0.15 s).
	PauseLimit = 0.3
	// timePrecision keeps milliseconds in timeline.json.
	timePrecision = 1000
	// teaserZoom: the teaser is the whole frame (cut.json has no zoom of it).
	teaserZoom = 1.0
)

// ErrEmptyPiece: a piece of cut.json left nothing of the source (its words are outside the source).
var ErrEmptyPiece = errors.New("the piece keeps nothing of the source")

// layoutData is what the layout of a reel is made of.
type layoutData struct {
	cut        *Cut
	transcript *Transcript
	// levels of the source sound; nil — the margins around the words.
	levels *ffmpeg.Levels
	// duration of the source on the timeline of the words; rate — the frame rate of the render.
	duration float64
	rate     float64
}

// wordTime is a word in the reel, seconds.
type wordTime struct {
	start, end float64
}

// reelLayout is the reel the cut makes: its parts (the pieces of the source in the order of the reel), the joints
// between them, its words, where the main part starts and how long it is.
type reelLayout struct {
	parts    []TimelinePart
	segments []ffmpeg.Segment
	joints   []TimelineJoint
	words    []TimelineWord
	// teaser and main are the times of the words of each part of the reel, by the index of the word.
	teaser, main map[int]wordTime
	mainStart    float64
	duration     float64
}

// piece is a span of cut.json in the order of the reel: the teaser or a segment.
type piece struct {
	kind     PartKind
	from, to int
	zoom     float64
}

// pieces are the teaser (with the teaser variant) and the segments of a valid cut, in the order of the reel.
func pieces(cut *Cut, t *Transcript) []piece {
	out := make([]piece, 0, len(cut.Segments)+1)

	add := func(kind PartKind, s Span, zoom float64) {
		from, _ := t.WordIndex(s.From)
		to, _ := t.WordIndex(s.To)
		out = append(out, piece{kind: kind, from: from, to: to, zoom: zoom})
	}

	if cut.Opening.Variant == TeaserOpeningVariant && cut.Opening.Teaser != nil {
		add(TeaserPartKind, *cut.Opening.Teaser, teaserZoom)
	}

	for _, s := range cut.Segments {
		add(MainPartKind, s.Span(), s.Zoom)
	}

	return out
}

// buildLayout lays a valid cut out: every piece is cut out of the source by the sound (roughcut.CutSpan: one piece
// may become several parts when its long pauses are compressed), the parts follow one another on the frame grid.
func buildLayout(d *layoutData) (*reelLayout, error) {
	words := make([]transcription.Word, 0, len(d.transcript.Words))
	for _, w := range d.transcript.Words {
		words = append(words, transcription.Word{Word: w.Word, Start: w.Start, End: w.End})
	}

	l := &reelLayout{teaser: map[int]wordTime{}, main: map[int]wordTime{}}
	mainSeen := false

	for i, p := range pieces(d.cut, d.transcript) {
		keep := roughcut.CutSpan(&roughcut.SpanData{
			Words: words, From: p.from, To: p.to, Levels: d.levels, Duration: d.duration, FrameRate: d.rate,
			MaxPause: PauseLimit,
		})
		if len(keep) == 0 {
			return nil, fmt.Errorf("failed to cut the piece %d (%s–%s): %w", i, WordID(p.from), WordID(p.to), ErrEmptyPiece)
		}

		if p.kind == MainPartKind && !mainSeen {
			l.mainStart, mainSeen = l.duration, true
		}

		l.addPiece(p, keep, words, d.rate)
	}

	return l, nil
}

// addPiece adds the kept intervals of a piece as parts, with the joints before them and their words.
func (l *reelLayout) addPiece(p piece, keep []roughcut.Interval, words []transcription.Word, rate float64) {
	owners := intervalWords(keep, words, p.from, p.to)

	for k, iv := range keep {
		part := TimelinePart{
			Kind: p.kind, From: WordID(owners[k].from), To: WordID(owners[k].to),
			SrcStart: roundTime(iv.Start), SrcEnd: roundTime(iv.End),
			ReelStart: roundTime(l.duration), ReelEnd: roundTime(l.duration + frameLength(iv, rate)), Zoom: p.zoom,
		}

		if n := len(l.parts); n > 0 {
			l.joints = append(l.joints, jointBefore(&l.parts[n-1], &part, k > 0))
		}

		times := l.main
		if p.kind == TeaserPartKind {
			times = l.teaser
		}

		for i := owners[k].from; i <= owners[k].to && owners[k].words; i++ {
			w := words[i]
			at := wordTime{
				start: l.duration + min(max(w.Start, iv.Start), iv.End) - iv.Start,
				end:   l.duration + min(max(w.End, iv.Start), iv.End) - iv.Start,
			}
			times[i] = at
			l.words = append(l.words, TimelineWord{
				ID: WordID(i), ReelStart: roundTime(at.start), ReelEnd: roundTime(at.end), Part: len(l.parts),
			})
		}

		l.parts = append(l.parts, part)
		l.segments = append(l.segments, ffmpeg.Segment{Start: iv.Start, End: iv.End})
		l.duration += frameLength(iv, rate)
	}
}

// jointBefore is the joint from the part prev to the part next: a pause compressed inside a piece (samePiece), the
// end of the teaser, or a border of two pieces.
func jointBefore(prev, next *TimelinePart, samePiece bool) TimelineJoint {
	kind := CutJointKind

	switch {
	case samePiece:
		kind = PauseJointKind
	case prev.Kind == TeaserPartKind && next.Kind == MainPartKind:
		kind = TeaserJointKind
	}

	return TimelineJoint{
		ReelTime: next.ReelStart, SrcBefore: prev.SrcEnd, SrcAfter: next.SrcStart, WordBefore: prev.To,
		WordAfter: next.From, Kind: kind,
	}
}

// owned is the words of an interval: from..to (indexes); words false — none has its middle in it (from and to are the
// nearest word then, for the ids of the part).
type owned struct {
	from, to int
	words    bool
}

// intervalWords gives every word from..to to the interval holding its middle (the nearest one if none does: a cut by
// the sound never passes a middle inside a piece, but the frame grid may move an edge by half a frame).
func intervalWords(keep []roughcut.Interval, words []transcription.Word, from, to int) []owned {
	out := make([]owned, len(keep))

	for i := from; i <= to; i++ {
		k := nearestInterval(keep, (words[i].Start+words[i].End)/2)
		if !out[k].words {
			out[k] = owned{from: i, to: i, words: true}

			continue
		}

		out[k].to = i
	}

	last := from

	for k := range out {
		if out[k].words {
			last = out[k].to

			continue
		}

		out[k] = owned{from: last, to: last}
	}

	return out
}

// nearestInterval is the interval holding t, or the nearest one.
func nearestInterval(keep []roughcut.Interval, t float64) int {
	best, distance := 0, math.Inf(1)

	for k, iv := range keep {
		d := max(iv.Start-t, t-iv.End, 0)
		if d < distance {
			best, distance = k, d
		}
	}

	return best
}

// frameLength is how long an interval on the frame grid lasts in the reel: whole frames, as the render trims it.
func frameLength(iv roughcut.Interval, rate float64) float64 {
	if rate <= 0 {
		return iv.End - iv.Start
	}

	return (math.Round(iv.End*rate) - math.Round(iv.Start*rate)) / rate
}

// roundTime keeps milliseconds.
func roundTime(t float64) float64 {
	return math.Round(t*timePrecision) / timePrecision
}
