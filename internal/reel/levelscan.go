package reel

import (
	"math"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/roughcut"
)

// The measurements of the sound of a reel (reel measure, W1.3) on its levels (ffmpeg.Runner.AudioLevels: RMS dBFS in
// 10 ms windows from the start of reel.mp4) against the threshold of speech.
const (
	// MinPause (s): a silence under the threshold this long inside the speech is a pause of measure.json.
	MinPause = 0.25
	// JointReach (s): the level at a joint is the loudest window this far before and after it.
	JointReach = 0.03
	// OnsetReach (s): the sound of a word is looked for this far around its start by Whisper.
	OnsetReach = 0.3
	// maxClick (windows): a burst above the threshold this short inside a silence is a click, not speech.
	maxClick = 2
	// silentLevel (dBFS) of a window outside the sound (before its start, after its end).
	silentLevel = -120.0
	// timePrecision keeps hundredths of a second, dbPrecision tenths of a dB.
	timePrecision = 100
	dbPrecision   = 10
)

// ThresholdSource is where the threshold of speech of a reel came from.
type ThresholdSource string

const (
	// SourceShiftedThreshold: the threshold of levels.json of the source, moved by the gain of the render (the reel's
	// integrated loudness minus the source's). The reel's own statistics would mislead: its pauses are compressed, so
	// the 10th percentile it takes for the noise floor falls on speech, and the threshold climbs into it.
	SourceShiftedThreshold ThresholdSource = "source threshold shifted by the gain of the render"
	// ReelThreshold: counted on the levels of the reel as on the source (no levels or loudness of the source).
	ReelThreshold ThresholdSource = "counted on the levels of the reel"
	// NoThreshold: the sound does not tell speech from silence; no pauses, no speech at the joints, the onsets of the
	// words are their starts by Whisper.
	NoThreshold ThresholdSource = "none: the sound has no contrast of speech and silence"
)

// SpeechThreshold is the threshold of speech of the reel (dBFS) and where it came from; 0 with NoThreshold.
func SpeechThreshold(
	source *Levels,
	sourceLoudness, reelLoudness *ffmpeg.Loudness,
	reel *ffmpeg.Levels,
) (float64, ThresholdSource) {
	if source != nil && source.Contrast && sourceLoudness != nil && reelLoudness != nil {
		return roundTo(source.Threshold+reelLoudness.Integrated-sourceLoudness.Integrated, dbPrecision),
			SourceShiftedThreshold
	}

	if reel == nil {
		return 0, NoThreshold
	}

	floor, loud, ok := roughcut.LevelStats(reel)
	if !ok || !roughcut.HasLevelContrast(floor, loud) {
		return 0, NoThreshold
	}

	return roundTo(roughcut.SpeechThreshold(floor, loud), dbPrecision), ReelThreshold
}

// speechWindows marks the windows above the threshold, without the clicks (bursts of maxClick windows or shorter
// between silences).
func speechWindows(db []float64, threshold float64) []bool {
	speech := make([]bool, len(db))
	for i, v := range db {
		speech[i] = v >= threshold
	}

	out := make([]bool, len(speech))
	copy(out, speech)

	for i := 0; i < len(speech); {
		if !speech[i] {
			i++

			continue
		}

		j := i
		for j < len(speech) && speech[j] {
			j++
		}

		if j-i <= maxClick && i > 0 && j < len(speech) {
			for k := i; k < j; k++ {
				out[k] = false
			}
		}

		i = j
	}

	return out
}

// FindPauses are the silences under the threshold longer than minLength inside the speech of the reel (not before its
// first or after its last speech window); clicks do not break a silence.
func FindPauses(levels *ffmpeg.Levels, threshold, minLength float64) []MeasurePause {
	if levels == nil || levels.Window <= 0 {
		return []MeasurePause{}
	}

	speech := speechWindows(levels.DB, threshold)
	pauses := []MeasurePause{}
	lastSpeech := -1

	for i, s := range speech {
		if !s {
			continue
		}

		if lastSpeech >= 0 && i-lastSpeech > 1 {
			start, end := float64(lastSpeech+1)*levels.Window, float64(i)*levels.Window
			if end-start > minLength {
				pauses = append(pauses, MeasurePause{
					ReelStart: roundTo(start, timePrecision),
					ReelEnd:   roundTo(end, timePrecision),
					Length:    roundTo(end-start, timePrecision),
				})
			}
		}

		lastSpeech = i
	}

	return pauses
}

// JointLevels are the loudest levels of the windows within reach before the moment (db_before) and after it
// (db_after), dBFS, tenths.
func JointLevels(levels *ffmpeg.Levels, at, reach float64) (before, after float64) {
	before = maxLevel(levels, at-reach, at)
	after = maxLevel(levels, at, at+reach)

	return before, after
}

// maxLevel is the loudest window that overlaps [from, to); silentLevel if none.
func maxLevel(levels *ffmpeg.Levels, from, to float64) float64 {
	loudest := silentLevel

	if levels == nil || levels.Window <= 0 {
		return loudest
	}

	first := max(int(math.Floor(from/levels.Window+epsilon)), 0)
	last := min(int(math.Ceil(to/levels.Window-epsilon)), len(levels.DB))

	for i := first; i < last; i++ {
		loudest = max(loudest, levels.DB[i])
	}

	return roundTo(loudest, dbPrecision)
}

// epsilon absorbs the error of a float time divided by the window.
const epsilon = 1e-6

// SoundOnset is where the sound of a word starts in the reel, by the levels: around its start by Whisper (at), within
// reach, and not before notBefore (the end of the word before it). If the level at the start is above the threshold,
// the sound is followed back to where it rises; if below, forward to the first window above. ok false if it is not
// found: no rise within the window (speech goes on from the word before) or no sound at all.
func SoundOnset(levels *ffmpeg.Levels, threshold, at, notBefore, reach float64) (float64, bool) {
	if levels == nil || levels.Window <= 0 || len(levels.DB) == 0 {
		return 0, false
	}

	speech := speechWindows(levels.DB, threshold)
	w := levels.Window
	lo := max(int(math.Ceil(max(at-reach, notBefore)/w-epsilon)), 0)
	hi := min(int(math.Floor((at+reach)/w+epsilon)), len(speech)-1)
	i := min(max(int(math.Floor(at/w+epsilon)), 0), len(speech)-1)

	if i < lo || lo > hi {
		return 0, false
	}

	if speech[i] {
		for i > lo && speech[i-1] {
			i--
		}

		if i == lo && i > 0 && speech[i-1] {
			return 0, false
		}

		return roundTo(float64(i)*w, timePrecision), true
	}

	for ; i <= hi; i++ {
		if speech[i] {
			return roundTo(float64(i)*w, timePrecision), true
		}
	}

	return 0, false
}

func roundTo(v, precision float64) float64 {
	return math.Round(v*precision) / precision
}
