package roughcut

import (
	"math"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

const (
	// maxSourceFrameRate caps the rate read from the file: a 120 fps slow-motion clip counts as 60 fps.
	maxSourceFrameRate = 60
	// MaxFrameRate caps the constant frame rate of the draft: a faster source drops every second (third…) frame,
	// 60 → 30, 59.94 → 29.97, 50 → 25. Half the frames are tone mapped, drawn and encoded: the render is about twice as
	// fast, and a talking head or a workout does not need more for a phone screen.
	MaxFrameRate = 30
	// minDividedFrameRate: a rate that only divides below it (40 → 20) is converted to MaxFrameRate instead.
	minDividedFrameRate = 24
	frameEpsilon        = 1e-6

	// junctionFade is the audio fade in and out of every kept fragment, against clicks at the joints.
	junctionFade = 0.01
)

// targetFrameRate is the constant frame rate of the result, kept as a rational (30000/1001): the rate of the source
// (sourceFrameRate) capped at MaxFrameRate (capFrameRate).
func targetFrameRate(info *ffmpeg.MediaInfo) ffmpeg.Rational {
	return capFrameRate(sourceFrameRate(info))
}

// sourceFrameRate is the nominal rate of the source (r_frame_rate; a variable frame rate phone clip is converted to
// it), the average one if the nominal is unknown or above maxSourceFrameRate, and maxSourceFrameRate for slow-motion
// clips.
func sourceFrameRate(info *ffmpeg.MediaInfo) ffmpeg.Rational {
	for _, rate := range []ffmpeg.Rational{info.RealFrameRate, info.AvgFrameRate} {
		if f := rate.Float(); f > 0 && f <= maxSourceFrameRate {
			return rate
		}
	}

	if info.RealFrameRate.Float() > 0 || info.AvgFrameRate.Float() > 0 {
		return ffmpeg.Rational{Num: maxSourceFrameRate, Den: 1}
	}

	return ffmpeg.Rational{}
}

// capFrameRate divides a rate above MaxFrameRate by the smallest whole number (at least 2) that brings it under the
// cap, so every kept frame is a frame of the source and the motion stays even: 60 → 30, 60000/1001 → 30000/1001,
// 50 → 25, 120 → 30. A rate that would fall below minDividedFrameRate (40 → 20) becomes MaxFrameRate. Lower rates are
// kept, reduced (60/2 → 30/1), so the same rate is always written the same way.
func capFrameRate(rate ffmpeg.Rational) ffmpeg.Rational {
	f := rate.Float()
	if f <= MaxFrameRate {
		return reduceRational(rate)
	}

	divisor := max(2, int64(math.Ceil(f/MaxFrameRate-frameEpsilon)))

	capped := reduceRational(ffmpeg.Rational{Num: rate.Num, Den: rate.Den * divisor})
	if capped.Float() < minDividedFrameRate {
		return ffmpeg.Rational{Num: MaxFrameRate, Den: 1}
	}

	return capped
}

// reduceRational divides the numerator and the denominator by their greatest common divisor; unknown stays as is.
func reduceRational(r ffmpeg.Rational) ffmpeg.Rational {
	if r.Num <= 0 || r.Den <= 0 {
		return r
	}

	a, b := r.Num, r.Den
	for b != 0 {
		a, b = b, a%b
	}

	if a <= 1 {
		return r
	}

	return ffmpeg.Rational{Num: r.Num / a, Den: r.Den / a}
}

// audioOffset is where the first audio sample is in the filter graph: ffmpeg has already subtracted the
// start_time of the file from every stream.
func audioOffset(info *ffmpeg.MediaInfo) float64 {
	return info.AudioStart - info.FormatStart
}

// sourceDuration is the length of the source on the transcript's timeline, which starts at the first
// audio sample: if the audio starts later than the file, the file is that much shorter for it.
func sourceDuration(info *ffmpeg.MediaInfo) float64 {
	return info.Duration - max(audioOffset(info), 0)
}
