package roughcut

import "math"

const usPerSecond = 1_000_000

// snapToFrames moves the edges of the kept intervals to the nearest frame of a fps video, so every rendered fragment
// holds whole frames and its picture lasts exactly as long as its sound: otherwise each joint would shift the picture
// against the sound and the transcript by up to a frame. Intervals that become empty are dropped, touching ones merged;
// nothing goes past duration. fps <= 0 changes nothing.
func snapToFrames(intervals []Interval, duration, fps float64) []Interval {
	if fps <= 0 {
		return append([]Interval(nil), intervals...)
	}

	snap := func(t float64) float64 {
		return roundMicro(min(math.Round(t*fps), math.Floor(duration*fps)) / fps)
	}

	keep := make([]Interval, 0, len(intervals))

	for _, iv := range intervals {
		s := Interval{Start: snap(iv.Start), End: snap(iv.End)}
		if s.End <= s.Start {
			continue
		}

		if n := len(keep); n > 0 && s.Start <= keep[n-1].End {
			keep[n-1].End = max(keep[n-1].End, s.End)

			continue
		}

		keep = append(keep, s)
	}

	return keep
}

func roundMicro(t float64) float64 {
	return math.Round(t*usPerSecond) / usPerSecond
}
