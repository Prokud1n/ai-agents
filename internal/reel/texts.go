package reel

import (
	"math"
	"strings"
	"unicode"

	"github.com/Prokud1n/ai-agents/internal/subtitles"
)

// When the texts of cut.json are shown: from the words they show, by fixed rules (reel render, W1.2).
const (
	// SubtitleHoldGap: a subtitle stays until the next one when the pause before it is at most this, seconds.
	SubtitleHoldGap = 0.5
	// SubtitleTail: otherwise it stays this long after the end of its last word.
	SubtitleTail = 0.3
	// MinSubtitleShown: a subtitle is shown at least this long (not into the next one).
	MinSubtitleShown = 0.6
	// UnderHookMinOverlap: a subtitle shown with the hook (or the topic title) less than this, seconds, is not under it
	// (W2.3: one that started 0.03 s before the topic ended stood under it all its 1.9 s, made the topic smaller and
	// jumped 200 px to the next one): it stands at its own place, and the hook or the topic makes no room for it.
	// timeline.json (under_hook), render and measure (by timeline.json) count it alike.
	UnderHookMinOverlap = 0.25
)

// subtitleTimes are the times of the subtitles of a valid cut: from the start of the sound of the first word (in its
// part of the reel) to the start of the sound of the next subtitle when it follows within SubtitleHoldGap of the end of
// the last word, otherwise SubtitleTail after it; at least MinSubtitleShown, never into the next subtitle, the end of
// the teaser (a subtitle of the teaser) or past the reel. A subtitle shown with the coloured lines of the hook stays at
// its time and stands under them (BelowUnderHook).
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

// underHook marks a subtitle shown while the hook with its lines is, at least UnderHookMinOverlap of it: it stands under
// them (BelowUnderHook), at its time. A hook without lines draws nothing: the subtitles keep their place.
func underHook(s TimelineSubtitle, hook *TimelineHook) TimelineSubtitle {
	if hook == nil || len(hook.Lines) == 0 ||
		min(s.ReelEnd, hook.ReelEnd)-max(s.ReelStart, hook.ReelStart) < UnderHookMinOverlap-timeEpsilon {
		return s
	}

	out := s
	out.UnderHook = BelowUnderHook

	return out
}

// clearTexts keeps the hook with its lines and the topic title off the subtitles shown with them for less than
// UnderHookMinOverlap (W2.3 review: such a subtitle stands at its own place, about 455 px, over the lines of the hook
// for up to 7 frames): the text ends when such a subtitle starts (or starts when it ends) — render shortens its fade
// to fit, the frame of the select animation and the zoom of the hook keep their time —, timeline.json has the times
// the texts are shown. The hook is cleared first: the titles are timed by titlesOf from the end it is shown to (a
// topic started under the hook is shown from there, as measure counts its lag), then the topic is cleared. Then the
// subtitles shown with the hook are marked under it (underHook).
func clearTexts(
	hook *TimelineHook,
	titlesOf func(hookEnd float64) []TimelineTitle,
	subs []TimelineSubtitle,
) (*TimelineHook, []TimelineTitle, []TimelineSubtitle) {
	shown := hook
	if hook != nil && len(hook.Lines) > 0 {
		cleared := *hook
		cleared.ReelStart, cleared.ReelEnd = clearOf(hook.ReelStart, hook.ReelEnd, subs)
		shown = &cleared
	}

	hookEnd := 0.0
	if shown != nil {
		hookEnd = shown.ReelEnd
	}

	titles := titlesOf(hookEnd)
	outTitles := make([]TimelineTitle, 0, len(titles))

	for _, t := range titles {
		if t.Kind == TopicTitleKind {
			t.ReelStart, t.ReelEnd = clearOf(t.ReelStart, t.ReelEnd, subs)
		}

		outTitles = append(outTitles, t)
	}

	outSubs := make([]TimelineSubtitle, 0, len(subs))
	for _, s := range subs {
		outSubs = append(outSubs, underHook(s, shown))
	}

	return shown, outTitles, outSubs
}

// clearOf is the time from start to end without the subtitles shown in it for less than UnderHookMinOverlap: it ends
// when one starts inside it, starts when one ends inside it.
func clearOf(start, end float64, subs []TimelineSubtitle) (from, to float64) {
	from, to = start, end

	for _, s := range subs {
		overlap := min(s.ReelEnd, to) - max(s.ReelStart, from)
		if overlap <= 0 || overlap >= UnderHookMinOverlap-timeEpsilon {
			continue
		}

		if s.ReelStart > from {
			to = min(to, s.ReelStart)
		} else {
			from = max(from, s.ReelEnd)
		}
	}

	return from, max(to, from)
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

// heardWord is a word of Whisper in a subtitle: its text and where its sound starts in the reel.
type heardWord struct {
	text string
	at   float64
}

// subtitleHeard are the words of every subtitle of a valid cut with the starts of their sound: its words from..to in
// the order of the reel within its part.
func subtitleHeard(cut *Cut, t *Transcript, l *reelLayout) [][]heardWord {
	out := make([][]heardWord, 0, len(cut.Subtitles))

	for _, s := range cut.Subtitles {
		kind, times := MainPartKind, l.main
		if s.Part == TeaserSubtitlePart {
			kind, times = TeaserPartKind, l.teaser
		}

		var heard []heardWord

		in := false

		for _, w := range l.words {
			if l.parts[w.Part].Kind != kind {
				continue
			}

			in = in || w.ID == s.From
			if !in {
				continue
			}

			i, _ := t.WordIndex(w.ID)
			heard = append(heard, heardWord{text: t.Words[i].Word, at: times[i].heard})

			if w.ID == s.To {
				break
			}
		}

		out = append(out, heard)
	}

	return out
}

// revealTimes are the moments the words of a subtitle text (subtitles.RevealWords) become opaque: the sound of its
// words in order when there are as many or they match one by one with the hyphenated words (alignReveal); otherwise
// (corrections, a number written otherwise) spread evenly from the sound of the first word to that of the last one,
// uneven true. No words: nil.
func revealTimes(text string, heard []heardWord) (times []float64, uneven bool) {
	tokens := subtitles.RevealWords(text)
	n := len(tokens)

	if n == 0 || len(heard) == 0 {
		return nil, false
	}

	if n == len(heard) {
		return heardTimes(heard), false
	}

	if aligned, ok := alignReveal(tokens, heard); ok {
		return aligned, false
	}

	first, last := heard[0].at, heard[len(heard)-1].at
	times = make([]float64, 0, n)

	for i := range n {
		at := first
		if n > 1 {
			at += (last - first) * float64(i) / float64(n-1)
		}

		times = append(times, at)
	}

	return times, true
}

// heardTimes are the starts of the sound of the words.
func heardTimes(heard []heardWord) []float64 {
	out := make([]float64, 0, len(heard))
	for _, w := range heard {
		out = append(out, w.at)
	}

	return out
}

// alignReveal gives every word of the text the sound of its word of Whisper, matching them by the letters: the same
// word, a hyphenated word of the text and the two words of Whisper that are its parts before and after the hyphen
// («во-вторых» and «во» «вторых»), or a hyphenated word of Whisper and the two words of the text that are its parts
// (both get its sound). ok false when a word does not match or the words do not come out even.
func alignReveal(tokens []string, heard []heardWord) ([]float64, bool) {
	times := make([]float64, 0, len(tokens))
	j := 0

	for i := 0; i < len(tokens); i++ {
		if j >= len(heard) {
			return nil, false
		}

		times = append(times, heard[j].at)

		switch {
		case sameWord(tokens[i], heard[j].text):
			j++
		case j+1 < len(heard) && splitsInto(tokens[i], heard[j].text, heard[j+1].text):
			j += 2
		case i+1 < len(tokens) && splitsInto(heard[j].text, tokens[i], tokens[i+1]):
			times = append(times, heard[j].at)
			i++
			j++
		default:
			return nil, false
		}
	}

	return times, j == len(heard)
}

// sameWord: the words are the same by the letters and digits (the case, «ё» and the hyphens ignored).
func sameWord(a, b string) bool {
	return strings.ReplaceAll(spelled(a), "-", "") == strings.ReplaceAll(spelled(b), "-", "")
}

// splitsInto: whole is hyphenated, head is its part before the first hyphen and tail the rest (by the letters and
// digits, the case, «ё» and the hyphens ignored).
func splitsInto(whole, head, tail string) bool {
	before, after, hyphenated := strings.Cut(strings.Trim(spelled(whole), "-"), "-")

	return hyphenated && before != "" && sameWord(before, head) && sameWord(after, tail)
}

// spelled is the letters, digits and hyphens of a word, lower case, «ё» as «е».
func spelled(word string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == 'ё' || r == 'Ё':
			return 'е'
		case r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return unicode.ToLower(r)
		default:
			return -1
		}
	}, word)
}
