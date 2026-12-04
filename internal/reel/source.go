package reel

import (
	"math"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/roughcut"
)

// SpeechBelowLoud (dB): the threshold of speech of the reel tools is at least this far under the loud speech (W1.6,
// roughcut.SpeechOptions). The share of the range of the rough cut puts it 35–40 dB under the speech on a clean source
// (the floor 60 dB under it), where breaths and the room between the phrases are heard as speech: they stayed in the
// tails, the pauses were not compressed. On the source of the first live run the breaths and noises between the words
// peaked 20.6–40 dB under the loud speech (the breath at a joint — 21.9), every word at most 15.5 dB under it: 21 dB
// keeps the words with a margin and leaves 34 of 36 breaths out (the rough cut's threshold — 7).
const SpeechBelowLoud = 21.0

// SpeechOptions are the options of the threshold of speech of reel render and reel measure.
func SpeechOptions() roughcut.SpeechOptions {
	return roughcut.SpeechOptions{BelowLoud: SpeechBelowLoud}
}

// levelPrecision keeps hundredths of a dB in levels.json: far below what the threshold of speech tells, and the file
// of a 4-minute source stays small (24 000 windows).
const levelPrecision = 100

// Levels is levels.json: the RMS level of the source sound, dBFS, in Window-second windows from the start of the source
// (the timeline of the transcript), with the noise floor, the loud speech and the threshold of speech of reel render
// and reel measure (SpeechOptions; breaths and the room are under it). Ending is the threshold of the rough cut: a
// level between it and Threshold right after the speech is its quiet ending (a fricative, a decay), kept up to
// roughcut.MaxQuietEnding. Without Contrast the sound does not tell speech from silence and both are 0.
type Levels struct {
	Window    float64   `json:"window"`
	DB        []float64 `json:"db"`
	Floor     float64   `json:"floor"`
	Loud      float64   `json:"loud"`
	Threshold float64   `json:"threshold"`
	Ending    float64   `json:"ending"`
	Contrast  bool      `json:"contrast"`
}

// NewLevels makes levels.json of the measured levels.
func NewLevels(l *ffmpeg.Levels) *Levels {
	out := &Levels{Window: l.Window, DB: make([]float64, 0, len(l.DB))}
	for _, db := range l.DB {
		out.DB = append(out.DB, roundLevel(db))
	}

	floor, loud, ok := roughcut.LevelStats(l)
	if !ok {
		return out
	}

	out.Floor, out.Loud = roundLevel(floor), roundLevel(loud)
	if roughcut.HasLevelContrast(floor, loud) {
		out.Contrast = true
		out.Threshold = roundLevel(SpeechOptions().Threshold(floor, loud))
		out.Ending = roundLevel(roughcut.SpeechThreshold(floor, loud))
	}

	return out
}

// FFmpeg is the levels as ffmpeg.Levels, for the packages that cut by them.
func (l *Levels) FFmpeg() *ffmpeg.Levels {
	return &ffmpeg.Levels{Window: l.Window, DB: append([]float64{}, l.DB...)}
}

func roundLevel(db float64) float64 {
	return math.Round(db*levelPrecision) / levelPrecision
}

// Source is source.json: what the commands need to know about the source. Width and Height are of the picture as
// stored, before Rotation (degrees); DisplayAspect is the width over the height as shown. FPS is the average frame
// rate as ffprobe gives it ("30000/1001"). Luma is nil if the picture was not measured.
type Source struct {
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	DisplayAspect float64 `json:"display_aspect"`
	Rotation      int     `json:"rotation"`
	FPS           string  `json:"fps"`
	Duration      float64 `json:"duration"`
	HDR           bool    `json:"hdr"`
	HasAudio      bool    `json:"has_audio"`
	Luma          *Luma   `json:"luma,omitempty"`
}

// Luma is the luma of a picture (0..255): the mean and the means of its upper and lower thirds.
type Luma struct {
	Mean   float64 `json:"mean"`
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
}

// lumaPrecision keeps tenths of a luma level.
const lumaPrecision = 10

// NewLuma is the luma of a measurement.
func NewLuma(l *ffmpeg.Luma) *Luma {
	round := func(v float64) float64 { return math.Round(v*lumaPrecision) / lumaPrecision }

	return &Luma{Mean: round(l.Mean), Top: round(l.Top), Bottom: round(l.Bottom)}
}

// aspectPrecision keeps four decimals of the aspect (0.5625).
const aspectPrecision = 10000

// NewSource makes source.json of the probe of the source and its luma (nil — not measured).
func NewSource(info *ffmpeg.MediaInfo, luma *ffmpeg.Luma) *Source {
	rate := info.AvgFrameRate
	if rate.Float() == 0 {
		rate = info.RealFrameRate
	}

	s := &Source{
		Width:         info.Width,
		Height:        info.Height,
		DisplayAspect: math.Round(info.DisplayAspect()*aspectPrecision) / aspectPrecision,
		Rotation:      info.Rotation,
		Duration:      info.Duration,
		HDR:           info.HDR(),
		HasAudio:      info.HasAudio,
	}

	if rate.Float() > 0 {
		s.FPS = rate.String()
	}

	if luma != nil {
		s.Luma = NewLuma(luma)
	}

	return s
}

// NearThreshold (dB): a word of the reel whose loudest window in the source is less than this over the threshold of
// speech is said quietly — its quiet parts may be taken for silence at a cut (reel render warns).
const NearThreshold = 3.0

// shortestTimedWord (s): a word Whisper gives a shorter time has no time of its own (misplaced by the recognition): its
// level tells nothing.
const shortestTimedWord = 0.05

// quietWords are the ids of the words of the reel (each once, in the order of the reel) whose loudest window in the
// source is under the threshold of speech of reel render + NearThreshold (not the words without a time of their own,
// shortestTimedWord); none without the contrast of the levels.
func quietWords(levels *Levels, t *Transcript, words []TimelineWord) []string {
	if levels == nil || !levels.Contrast || levels.Window <= 0 {
		return nil
	}

	threshold := SpeechOptions().Threshold(levels.Floor, levels.Loud) // a levels.json of before W1.6 has another one
	seen := make(map[string]bool, len(words))

	var out []string

	for _, w := range words {
		i, ok := t.WordIndex(w.ID)
		if !ok || seen[w.ID] {
			continue
		}

		seen[w.ID] = true
		word := t.Words[i]

		if word.End-word.Start >= shortestTimedWord && levels.peak(word.Start, word.End) < threshold+NearThreshold {
			out = append(out, w.ID)
		}
	}

	return out
}

// peak is the loudest window of [from, to) (at least the window holding from), dBFS.
func (l *Levels) peak(from, to float64) float64 {
	first := max(int(math.Floor(from/l.Window)), 0)
	last := min(max(int(math.Ceil(to/l.Window)), first+1), len(l.DB))
	loudest := silentLevel

	for i := first; i < last; i++ {
		loudest = max(loudest, l.DB[i])
	}

	return loudest
}
