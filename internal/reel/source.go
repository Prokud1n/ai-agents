package reel

import (
	"math"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/roughcut"
)

// levelPrecision keeps hundredths of a dB in levels.json: far below what the threshold of speech tells, and the file
// of a 4-minute source stays small (24 000 windows).
const levelPrecision = 100

// Levels is levels.json: the RMS level of the source sound, dBFS, in Window-second windows from the start of the source
// (the timeline of the transcript), with the noise floor, the loud speech and the threshold of speech as the rough cut
// counts them. Without Contrast the sound does not tell speech from silence and Threshold is 0.
type Levels struct {
	Window    float64   `json:"window"`
	DB        []float64 `json:"db"`
	Floor     float64   `json:"floor"`
	Loud      float64   `json:"loud"`
	Threshold float64   `json:"threshold"`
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
		out.Threshold = roundLevel(roughcut.SpeechThreshold(floor, loud))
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
