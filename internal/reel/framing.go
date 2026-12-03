package reel

import (
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// framingSpans are the scales of the reel as cut.json decides them: every part at the zoom of its segment (the teaser
// at 1, in black and white), the time of the hook at opening.hook.zoom — it replaces the zoom of the part under it.
// Neighbours of the same look are one span.
func framingSpans(parts []TimelinePart, hook *TimelineHook, hookZoom float64) []ffmpeg.FrameSpan {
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
		if hook == nil || hook.ReelEnd <= p.ReelStart || hook.ReelStart >= p.ReelEnd {
			add(ffmpeg.FrameSpan{Start: p.ReelStart, End: p.ReelEnd, Zoom: p.Zoom, Gray: gray})

			continue
		}

		from, to := max(hook.ReelStart, p.ReelStart), min(hook.ReelEnd, p.ReelEnd)
		add(ffmpeg.FrameSpan{Start: p.ReelStart, End: from, Zoom: p.Zoom, Gray: gray})
		add(ffmpeg.FrameSpan{Start: from, End: to, Zoom: hookZoom, Gray: gray})
		add(ffmpeg.FrameSpan{Start: to, End: p.ReelEnd, Zoom: p.Zoom, Gray: gray})
	}

	return spans
}
