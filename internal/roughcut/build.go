package roughcut

import (
	"math"

	"github.com/Prokud1n/ai-agents/internal/transcription"
)

const (
	// Margins kept around words at every cut, so the attack and the tail of consonants are not clipped. Whisper's word
	// times are off by tens of milliseconds, and the endings of Russian words are often cut short in them (the sound
	// goes on after the word's end): 0.08/0.12 s clipped phrases (T3.19b). Together they fit the default pause
	// threshold (0.3 s), so the margins are not shrunk. With the sound level (levels.go) they bound where the cut point
	// is looked for around removed words.
	defaultPadBefore = 0.12
	defaultPadAfter  = 0.18

	msPerSecond = 1000
	minCut      = 0.001 // shorter differences are rounding noise, not cuts
)

// effectiveSettings shrinks the margins in proportion when they do not fit into MaxPause: the silence
// left at a cut is PadAfter + PadBefore and must not be longer than the longest allowed pause.
func effectiveSettings(s Settings) Settings {
	out := s

	if out.PadBefore < 0 {
		out.PadBefore = 0
	}

	if out.PadAfter < 0 {
		out.PadAfter = 0
	}

	if pads := out.PadBefore + out.PadAfter; pads > out.MaxPause && pads > 0 {
		k := max(out.MaxPause, 0) / pads
		out.PadBefore = roundTime(out.PadBefore * k)
		out.PadAfter = roundTime(out.PadAfter * k)
	}

	return out
}

// intervalBuilder walks the words once and collects the kept intervals.
type intervalBuilder struct {
	words    []transcription.Word
	settings Settings
	keep     []Interval
	cur      Interval
	open     bool
	prev     int   // last kept word
	pending  []int // removed words since the last kept one
	// grid places the cut points by the sound level; nil: the margins around the words.
	grid *cutGrid
}

func buildIntervals(
	words []transcription.Word,
	removed []bool,
	duration float64,
	settings Settings,
	grid *cutGrid,
) []Interval {
	b := &intervalBuilder{words: words, settings: settings, prev: -1, grid: grid}

	for i := range words {
		if removed[i] {
			b.pending = append(b.pending, i)

			continue
		}

		b.addWord(i)
	}

	b.finish(duration)

	return b.keep
}

func (b *intervalBuilder) addWord(i int) {
	w := b.words[i]

	if !b.open {
		from := 0.0
		if len(b.pending) > 0 {
			from = b.words[b.pending[len(b.pending)-1]].End
		}

		start := min(max(w.Start-b.settings.PadBefore, from, 0), w.Start)
		if b.grid != nil {
			start = b.gridStart(w, from)
		}

		b.pending = b.pending[:0]
		b.cur, b.open, b.prev = Interval{Start: start, End: w.End}, true, i

		return
	}

	end, next := b.joint(b.words[b.prev], w)

	if next > end {
		if b.grid != nil {
			// By the sound the tail may end inside a word Whisper stretched into the silence (past its middle).
			b.cur.End = max(end, b.cur.Start)
		} else {
			b.cur.End = max(b.cur.End, end)
		}

		b.keep = append(b.keep, b.cur)
		b.cur = Interval{Start: next, End: w.End}
	}

	b.cur.End = max(b.cur.End, w.End)
	b.prev = i
	b.pending = b.pending[:0]
}

// gridStart is the start of the kept speech before its first word w by the sound, not before from (the end of the
// removed word before it by Whisper, the source start): at the border of the sound of the removed word, the lead
// before w at a joint of a reel (pieceLead: padBefore..leadMin before the sound of w, found inside the word too, so a
// breath under the threshold before it stays out).
func (b *intervalBuilder) gridStart(w transcription.Word, from float64) float64 {
	if len(b.pending) > 0 {
		from = b.grid.levels.removedBorder(from, w.Start, forward)
	}

	return b.grid.pieceLead(w, from, b.settings.PadBefore)
}

// joint is where the kept word prev ends and the kept word w starts in the reel: a cut [end, next) between them,
// none when next <= end. Removed words between them are cut with the margins (or at the quietest points), a pause
// longer than MaxPause down to the margins (or to a breath of the silence actually heard).
func (b *intervalBuilder) joint(prev, w transcription.Word) (end, next float64) {
	end, next = prev.End+b.settings.PadAfter, w.Start-b.settings.PadBefore

	switch {
	case len(b.pending) > 0:
		first, last := b.words[b.pending[0]], b.words[b.pending[len(b.pending)-1]]
		if b.grid != nil {
			return b.grid.around(prev, w, first.Start, last.End, b.settings)
		}

		end = max(min(end, first.Start), prev.End)
		next = min(max(next, last.End), w.Start)
	case b.grid != nil:
		if cutEnd, cutNext, ok := b.grid.pause(prev, w, b.settings.MaxPause); ok {
			return cutEnd, cutNext
		}

		return end, end
	case w.Start-prev.End <= b.settings.MaxPause:
		next = end // a short pause stays as it is
	}

	return end, next
}

func (b *intervalBuilder) finish(duration float64) {
	if !b.open {
		return
	}

	prev := b.words[b.prev]
	end, to := prev.End+b.settings.PadAfter, max(duration, prev.End)

	if len(b.pending) > 0 {
		end = max(min(end, b.words[b.pending[0]].Start), prev.End)
		to = max(b.words[b.pending[0]].Start, prev.End)
	}

	if b.grid != nil {
		if len(b.pending) > 0 {
			to = max(b.grid.levels.removedBorder(to, prev.End, backward), prev.End)
		}

		// A piece of a reel: the end by the sound, not by Whisper's end of the word (it may be stretched).
		b.cur.End = max(b.grid.pieceEnd(prev, to), b.cur.Start)
		end = b.cur.End
	}

	b.cur.End = min(max(b.cur.End, end), max(duration, prev.End))
	b.keep = append(b.keep, b.cur)
	b.keep = roundIntervals(b.keep)
}

func roundIntervals(intervals []Interval) []Interval {
	out := make([]Interval, 0, len(intervals))

	for _, iv := range intervals {
		r := Interval{Start: roundTime(iv.Start), End: roundTime(iv.End)}
		if r.End-r.Start >= minCut {
			out = append(out, r)
		}
	}

	return out
}

// roundTime drops float noise (12.300000000001 -> 12.3) and keeps milliseconds.
func roundTime(seconds float64) float64 {
	return math.Round(seconds*msPerSecond) / msPerSecond
}
