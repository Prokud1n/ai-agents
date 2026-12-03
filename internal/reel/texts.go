package reel

import (
	"math"
)

// When the texts of cut.json are shown: from the words they show, by fixed rules (reel render, W1.2).
const (
	// SubtitleHoldGap: a subtitle stays until the next one when the pause before it is at most this, seconds.
	SubtitleHoldGap = 0.5
	// SubtitleTail: otherwise it stays this long after the end of its last word.
	SubtitleTail = 0.3
	// MinSubtitleShown: a subtitle is shown at least this long (not into the next one).
	MinSubtitleShown = 0.6
)

// subtitleTimes are the times of the subtitles of a valid cut: from the start of the sound of the first word (in its
// part of the reel) to the start of the sound of the next subtitle when it follows within SubtitleHoldGap of the end of
// the last word, otherwise SubtitleTail after it; at least MinSubtitleShown, never into the next subtitle, the end of
// the teaser (a subtitle of the teaser) or past the reel. Then the hook: a subtitle that starts under it starts at its
// end (ShiftedUnderHook), one wholly under it is not shown (HiddenUnderHook).
func subtitleTimes(cut *Cut, t *Transcript, l *reelLayout, hook *TimelineHook) []TimelineSubtitle {
	type shown struct {
		start, last float64
		teaser      bool
	}

	spans := make([]shown, 0, len(cut.Subtitles))

	for _, s := range cut.Subtitles {
		times := l.main
		if s.Part == TeaserSubtitlePart {
			times = l.teaser
		}

		from, _ := t.WordIndex(s.From)
		to, _ := t.WordIndex(s.To)
		spans = append(spans, shown{start: times[from].heard, last: times[to].end, teaser: s.Part == TeaserSubtitlePart})
	}

	out := make([]TimelineSubtitle, 0, len(spans))

	for i, s := range spans {
		next := math.Inf(1)
		if i+1 < len(spans) {
			next = spans[i+1].start
		}

		end := s.last + SubtitleTail
		if next-s.last <= SubtitleHoldGap {
			end = next
		}

		end = min(max(end, s.start+MinSubtitleShown), next, l.duration)
		if s.teaser {
			end = min(end, l.mainStart)
		}

		out = append(out, underHook(TimelineSubtitle{
			Index: i, Text: cut.Subtitles[i].Text, ReelStart: roundTime(s.start), ReelEnd: roundTime(max(end, s.start)),
		}, hook))
	}

	return out
}

// underHook moves the start of a subtitle that starts under the hook to its end, or hides one wholly under it.
func underHook(s TimelineSubtitle, hook *TimelineHook) TimelineSubtitle {
	if hook == nil || s.ReelStart >= hook.ReelEnd || s.ReelEnd <= hook.ReelStart {
		return s
	}

	out := s
	if s.ReelEnd <= hook.ReelEnd {
		out.UnderHook = HiddenUnderHook

		return out
	}

	out.ReelStart, out.UnderHook = hook.ReelEnd, ShiftedUnderHook

	return out
}

// hookTime is when the hook is shown: from the start of the main part for HookDuration of its phrase (to the end of
// the word hook.until), the end on the frame grid, never past the reel.
func hookTime(cut *Cut, t *Transcript, l *reelLayout, rate float64) *TimelineHook {
	h := cut.Opening.Hook
	until, _ := t.WordIndex(h.Until)
	end := l.mainStart + HookDuration(l.main[until].end-l.mainStart)

	if rate > 0 {
		end = math.Round(end*rate) / rate
	}

	return &TimelineHook{
		ReelStart: roundTime(l.mainStart), ReelEnd: roundTime(min(end, l.duration)),
		Lines: append([]string{}, h.Lines...),
	}
}

// titleTimes are the times of the titles of a valid cut: from the start of the sound of the word at to the end of the
// word until (the end of the reel for UntilEnd); a title that would start under the hook starts at its end.
func titleTimes(cut *Cut, t *Transcript, l *reelLayout, hookEnd float64) []TimelineTitle {
	out := make([]TimelineTitle, 0, len(cut.Titles))

	for i, title := range cut.Titles {
		at, _ := t.WordIndex(title.At)
		start, end := l.main[at].heard, l.duration

		if title.Until != UntilEnd {
			until, _ := t.WordIndex(title.Until)
			end = l.main[until].end
		}

		start = max(start, hookEnd)

		out = append(out, TimelineTitle{
			Index: i, Kind: title.Kind, Text: title.Text, ReelStart: roundTime(start),
			ReelEnd: roundTime(max(end, start)),
		})
	}

	return out
}
