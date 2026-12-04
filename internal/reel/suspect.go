package reel

import (
	"math"
	"unicode"

	"github.com/Prokud1n/ai-agents/internal/roughcut"
)

// Suspect words (W2.3): Whisper merges a stutter — a word said twice with a short silence between — into one word
// (on the run of 04.12: a «word» of 1.02 s, two bursts of speech at -10…-20 dB and 0.1 s of -55…-71 dB between them;
// the retranscription did not see it either). The editor and the critic do not listen to the sound: transcript.json
// and measure.json show such words. Only a measurement, no decision.
const (
	// SuspectGap: the bursts of speech inside a word are apart when a silence (windows at or under the ending level of
	// levels.json, the quiet endings over it) at least this long, seconds, is between them; a shorter dip is the
	// closure of a stop.
	SuspectGap = 0.08
	// SuspectStretch: a word whose sound is longer than this many times its expected length (ExpectedWordDuration)
	// is suspect: a repeat or a stretched sound. The sound, not Whisper's time: Whisper stretches short words 0.3–0.6 s
	// into the silence around them.
	SuspectStretch = 2.0
	// suspectEdge: a run of speech at an edge of the word shorter than this, seconds, is the tail or the start of the
	// word next to it (Whisper's edges are off by tens of milliseconds), not a burst of the word.
	suspectEdge = 0.1
	// suspectBase and suspectPerLetter make the expected length of a word: about 0.4 s for a word of four letters, as
	// the trainer speaks.
	suspectBase      = 0.15
	suspectPerLetter = 0.07
	// suspectBursts: a word of this many bursts or more is suspect (Word.Bursts is set only then).
	suspectBursts = 2
)

// ExpectedWordDuration is how long a word of its letters (and digits) is usually said, seconds.
func ExpectedWordDuration(word string) float64 {
	letters := 0

	for _, r := range word {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letters++
		}
	}

	return suspectBase + suspectPerLetter*float64(letters)
}

// MarkSuspects is the transcript with Bursts and Suspect of every word measured on the levels of the source (the ids,
// the times and the texts are as they are): bursts of speech apart by SuspectGap (wordBursts), a word whose sound
// (from its first to its last window of speech; Whisper's time without the contrast of the levels) is longer than
// SuspectStretch times ExpectedWordDuration. A long vowel said without a silence in it has one burst: it is suspect
// only by its length.
func MarkSuspects(t *Transcript, levels *Levels) *Transcript {
	out := *t
	out.Words = make([]Word, 0, len(t.Words))

	for _, w := range t.Words {
		marked := w
		marked.Bursts = 0

		bursts, sound := wordBursts(levels, w.Start, w.End)
		if bursts >= suspectBursts {
			marked.Bursts = bursts
		}

		marked.Suspect = marked.Bursts > 0 || sound > SuspectStretch*ExpectedWordDuration(w.Word)
		out.Words = append(out.Words, marked)
	}

	return &out
}

// SuspectCount is the number of the suspect words of the transcript.
func SuspectCount(t *Transcript) int {
	n := 0

	for _, w := range t.Words {
		if w.Suspect {
			n++
		}
	}

	return n
}

// wordBursts is the number of the bursts of speech in [start, end) and how long its sound is, seconds (from the
// start of its first window of speech to the end of its last one): the windows of speech as reel render counts them
// (over the threshold of SpeechOptions, roughcut.HeardSpeech without the clicks), without the runs at an edge shorter
// than suspectEdge (the word next to it); a new burst after a silence of at least SuspectGap at or under the ending
// level. Without the contrast of the levels: no bursts, the sound is Whisper's time.
func wordBursts(levels *Levels, start, end float64) (bursts int, sound float64) {
	if levels == nil || !levels.Contrast || levels.Window <= 0 {
		return 0, end - start
	}

	first := max(int(math.Floor(start/levels.Window)), 0)
	last := min(int(math.Ceil(end/levels.Window)), len(levels.DB))

	if first >= last {
		return 0, 0
	}

	// A levels.json of before W1.6 has other thresholds: both are counted of the floor and the loud speech.
	threshold := SpeechOptions().Threshold(levels.Floor, levels.Loud)
	ending := roughcut.SpeechThreshold(levels.Floor, levels.Loud)
	db := levels.DB[first:last]

	over := make([]bool, len(db))
	for i, v := range db {
		over[i] = v > threshold
	}

	speech := withoutEdgeRuns(roughcut.HeardSpeech(over, levels.Window, nil),
		int(math.Round(suspectEdge/levels.Window)))
	bursts, from, to := countBursts(speech, db, ending, int(math.Round(SuspectGap/levels.Window)))
	if bursts == 0 {
		return 0, 0
	}

	return bursts, float64(to-from) * levels.Window
}

// countBursts counts the runs of the windows of speech apart by a silence of at least gap windows at or under the
// ending level; from and to are the first window of speech and the one after the last.
func countBursts(speech []bool, db []float64, ending float64, gap int) (bursts, from, to int) {
	seen, run, longest := false, 0, 0
	from, to = -1, -1

	for i, s := range speech {
		switch {
		case s:
			if !seen || longest >= gap {
				bursts++
			}

			if !seen {
				from = i
			}

			seen, run, longest, to = true, 0, 0, i+1
		case db[i] <= ending:
			run++
			longest = max(longest, run)
		default:
			run = 0
		}
	}

	return bursts, from, to
}

// withoutEdgeRuns is the windows of speech without a run that touches the first or the last window and is shorter
// than shortest windows.
func withoutEdgeRuns(speech []bool, shortest int) []bool {
	out := append([]bool{}, speech...)

	drop := func(from, step int) {
		n := 0
		for i := from; i >= 0 && i < len(out) && out[i]; i += step {
			n++
		}

		if n > 0 && n < shortest {
			for k := range n {
				out[from+step*k] = false
			}
		}
	}

	drop(0, 1)
	drop(len(out)-1, -1)

	return out
}
