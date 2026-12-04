package reel

import (
	"math"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// HookZoomSnap: the scale of the hook ends at a joint this close (seconds) to the end of the hook instead, so the
// change of the scale hides in the cut; the texts of the hook keep their times.
const HookZoomSnap = 0.3

// hookZoom is the time of the reel shown at opening.hook.zoom: from the start of the hook to its end, or to the
// joint within HookZoomSnap of it. midPhrase: no joint is near and the part under the end of the hook has another
// zoom — the scale changes in the middle of the speech.
type hookZoom struct {
	start, end, zoom float64
	midPhrase        bool
}

// hookZoomOf places the scale of the hook over the parts.
func hookZoomOf(parts []TimelinePart, hook *TimelineHook, zoom float64) hookZoom {
	out := hookZoom{start: hook.ReelStart, end: hook.ReelEnd, zoom: zoom}
	nearest := math.Inf(1)

	for _, p := range parts {
		if d := math.Abs(p.ReelStart - hook.ReelEnd); p.ReelStart > hook.ReelStart && d <= HookZoomSnap+gridEpsilon &&
			d < nearest {
			out.end, nearest = p.ReelStart, d
		}
	}

	if !math.IsInf(nearest, 1) {
		return out
	}

	for _, p := range parts {
		if p.ReelStart < hook.ReelEnd && hook.ReelEnd < p.ReelEnd && p.Zoom != zoom {
			out.midPhrase = true
		}
	}

	return out
}

// framingSpans are the scales of the reel as cut.json decides them: every part at the zoom of its segment (the teaser
// at opening.teaser.zoom, in black and white), the time of the hook's scale (hookZoomOf) at opening.hook.zoom — it replaces the zoom of
// the part under it. Neighbours of the same look are one span.
func framingSpans(parts []TimelinePart, hz hookZoom) []ffmpeg.FrameSpan {
	var spans []ffmpeg.FrameSpan

	add := func(s ffmpeg.FrameSpan) {
		if s.End <= s.Start {
			return
		}

		if n := len(spans); n > 0 && spans[n-1].Zoom == s.Zoom && spans[n-1].Gray == s.Gray &&
			spans[n-1].End == s.Start {
			spans[n-1].End = s.End

			return
		}

		spans = append(spans, s)
	}

	for _, p := range parts {
		gray := p.Kind == TeaserPartKind
		if hz.end <= p.ReelStart || hz.start >= p.ReelEnd {
			add(ffmpeg.FrameSpan{Start: p.ReelStart, End: p.ReelEnd, Zoom: p.Zoom, Gray: gray})

			continue
		}

		from, to := max(hz.start, p.ReelStart), min(hz.end, p.ReelEnd)
		add(ffmpeg.FrameSpan{Start: p.ReelStart, End: from, Zoom: p.Zoom, Gray: gray})
		add(ffmpeg.FrameSpan{Start: from, End: to, Zoom: hz.zoom, Gray: gray})
		add(ffmpeg.FrameSpan{Start: to, End: p.ReelEnd, Zoom: p.Zoom, Gray: gray})
	}

	return spans
}
