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
	// WordMargin (s): a burst above the threshold that overlaps no word of the timeline widened by it is a breath or a
	// noise, not speech: it does not break a pause (roughcut.HeardSpeech, as reel render counts it).
	WordMargin = roughcut.BurstWordMargin
	// silentLevel (dBFS) of a window outside the sound (before its start, after its end).
	silentLevel = -120.0
	// measurePrecision keeps hundredths of a second, dbPrecision tenths of a dB.
	measurePrecision = 100
	dbPrecision      = 10
)

// ThresholdSource is where the threshold of speech of a reel came from (measure.json threshold_source).
type ThresholdSource string

const (
	// SourceShiftedThreshold: the threshold of levels.json of the source, moved by the gain of the render (the reel's
	// integrated loudness minus the source's). The reel's own statistics would mislead: its pauses are compressed, so
	// the 10th percentile it takes for the noise floor falls on speech, and the threshold climbs into it.
	SourceShiftedThreshold ThresholdSource = "source_shifted"
	// ReelThreshold: counted on the levels of the reel as on the source (no levels or loudness of the source).
	ReelThreshold ThresholdSource = "reel"
	// NoThreshold: the sound does not tell speech from silence; no pauses, no speech at the joints, the onsets of the
	// words are their starts by Whisper.
	NoThreshold ThresholdSource = "none"
)

// SpeechLevel is the threshold of speech of a reel and the level of its quiet ending (Levels.Ending), dBFS.
type SpeechLevel struct {
	Threshold float64
	Ending    float64
}

// SpeechThreshold is the threshold of speech of the reel (dBFS) and where it came from; zero with NoThreshold. It is
// the threshold reel render cut by (SpeechOptions of the floor and the loud speech of levels.json; an older
// levels.json with the rough cut's threshold gets it too), moved by the gain of the render.
func SpeechThreshold(
	source *Levels,
	sourceLoudness, reelLoudness *ffmpeg.Loudness,
	reel *ffmpeg.Levels,
) (SpeechLevel, ThresholdSource) {
	if source != nil && source.Contrast && sourceLoudness != nil && reelLoudness != nil {
		gain := reelLoudness.Integrated - sourceLoudness.Integrated

		return speechLevelOf(source.Floor+gain, source.Loud+gain), SourceShiftedThreshold
	}

	if reel == nil {
		return SpeechLevel{}, NoThreshold
	}

	floor, loud, ok := roughcut.LevelStats(reel)
	if !ok || !roughcut.HasLevelContrast(floor, loud) {
		return SpeechLevel{}, NoThreshold
	}

	return speechLevelOf(floor, loud), ReelThreshold
}

// speechLevelOf is the threshold of speech of reel render (SpeechOptions) and the level of the quiet ending of a sound
// with the noise floor and the loud speech.
func speechLevelOf(floor, loud float64) SpeechLevel {
	return SpeechLevel{
		Threshold: roundTo(SpeechOptions().Threshold(floor, loud), dbPrecision),
		Ending:    roundTo(roughcut.SpeechThreshold(floor, loud), dbPrecision),
	}
}

// speechWindows marks the windows of speech as reel render counts them (roughcut.HeardSpeech): above the threshold,
// without the clicks (bursts of roughcut.MaxClick windows or shorter between silences) and, with the words of the
// timeline, without the bursts that overlap no word widened by WordMargin (a breath, a noise); a burst right next to
// the speech (a stop) is its part.
func speechWindows(levels *ffmpeg.Levels, threshold float64, words []TimelineWord) []bool {
	over := make([]bool, len(levels.DB))
	for i, v := range levels.DB {
		over[i] = v >= threshold
	}

	if len(words) == 0 {
		return roughcut.HeardSpeech(over, levels.Window, nil)
	}

	return roughcut.HeardSpeech(over, levels.Window, func(from, to float64) bool { return overlapsWord(from, to, words) })
}

// FindPauses are the silences under the threshold longer than minLength inside the speech of the reel (not before its
// first or after its last speech window). Clicks do not break a silence, and with the words of the timeline neither
// does a burst that overlaps no word (widened by WordMargin): a breath, a noise. The quiet ending of the speech on
// both sides of a silence (over level.Ending, at most roughcut.MaxQuietEnding, or held over a short hole —
// roughcut.JointEnding) is not in it, as reel render keeps it.
func FindPauses(levels *ffmpeg.Levels, level SpeechLevel, minLength float64, words []TimelineWord) []MeasurePause {
	if levels == nil || levels.Window <= 0 {
		return []MeasurePause{}
	}

	speech := speechWindows(levels, level.Threshold, words)

	pauses := []MeasurePause{}
	lastSpeech := -1

	for i, s := range speech {
		if !s {
			continue
		}

		if lastSpeech >= 0 && i-lastSpeech > 1 {
			from, to := withoutEndings(levels, level.Ending, lastSpeech+1, i)
			start, end := float64(from)*levels.Window, float64(to)*levels.Window
			if end-start > minLength {
				pauses = append(pauses, MeasurePause{
					ReelStart: roundTo(start, measurePrecision),
					ReelEnd:   roundTo(end, measurePrecision),
					Length:    roundTo(end-start, measurePrecision),
				})
			}
		}

		lastSpeech = i
	}

	return pauses
}

// withoutEndings is the silence [from, to) (window indexes) without the quiet endings of the speech on its sides: the
// windows over ending right after the speech before it and right before the speech after it, at most
// roughcut.MaxQuietEnding of each, or, held over a short hole, roughcut.JointEnding (W2.2: reel render keeps the
// quiet ending after a closure at a joint).
func withoutEndings(levels *ffmpeg.Levels, ending float64, from, to int) (start, end int) {
	most := int(math.Round(roughcut.MaxQuietEnding / levels.Window))
	start, end = from, to

	for start < end && start-from < most && levels.DB[start] > ending {
		start++
	}

	for end > start && to-end < most && levels.DB[end-1] > ending {
		end--
	}

	start = max(start, min(from+roughcut.JointEnding(levels.DB, levels.Window, ending, from, 1), end))
	end = min(end, max(to-roughcut.JointEnding(levels.DB, levels.Window, ending, to-1, -1), start))

	return start, end
}

// overlapsWord: [from, to) overlaps a word of the timeline widened by WordMargin.
func overlapsWord(from, to float64, words []TimelineWord) bool {
	for _, w := range words {
		if w.ReelStart-WordMargin < to && w.ReelEnd+WordMargin > from {
			return true
		}
	}

	return false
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
// the sound is followed back to where it rises; if below, forward to the first window above. The quiet start of the
// sound before it (windows over level.Ending, at most roughcut.MaxQuietEnding) is its part, as reel render counts the
// onset (roughcut.Onsets). ok false if it is not found: no rise within the window (speech goes on from the word
// before) or no sound at all.
func SoundOnset(levels *ffmpeg.Levels, level SpeechLevel, at, notBefore, reach float64) (float64, bool) {
	if levels == nil || levels.Window <= 0 || len(levels.DB) == 0 {
		return 0, false
	}

	speech := speechWindows(levels, level.Threshold, nil)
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

		return quietStart(levels, level.Ending, i, lo), true
	}

	for ; i <= hi; i++ {
		if speech[i] {
			return quietStart(levels, level.Ending, i, lo), true
		}
	}

	return 0, false
}

// quietStart is the start of the sound whose speech starts at the window i: the windows over ending right before it,
// at most roughcut.MaxQuietEnding of them, not before the window lo; seconds.
func quietStart(levels *ffmpeg.Levels, ending float64, i, lo int) float64 {
	most := int(math.Round(roughcut.MaxQuietEnding / levels.Window))

	for k := 0; k < most && i > lo && levels.DB[i-1] > ending; k++ {
		i--
	}

	return roundTo(float64(i)*levels.Window, measurePrecision)
}

func roundTo(v, precision float64) float64 {
	return math.Round(v*precision) / precision
}
