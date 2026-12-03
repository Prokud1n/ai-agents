package reel

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The limits of cut.json (contracts of W1). Durations are seconds.
const (
	// MinReelDuration and MaxReelDuration bound the length of the reel by its words (teaser and segments).
	MinReelDuration = 5.0
	MaxReelDuration = 180.0
	// MinZoom and MaxZoom bound the scale of the picture of a segment and under the hook.
	MinZoom = 1.0
	MaxZoom = 1.6
	// MaxHookLines and MaxHookLineRunes bound the hook: 1..MaxHookLines lines, upper case.
	MaxHookLines     = 3
	MaxHookLineRunes = 28
	// MaxTextLines and MaxTextLineRunes bound a subtitle and a title ("\n" breaks the line).
	MaxTextLines     = 2
	MaxTextLineRunes = 32
	// HookMinDuration and HookMaxDuration: the hook is shown from the start of the main part to the end of the word its
	// phrase ends on, within these; a title must not start before the longest hook ends.
	HookMinDuration = 2.0
	HookMaxDuration = 3.5
	// ForbiddenChars are not allowed in any text of the reel (ASS markup).
	ForbiddenChars = `{}\<>`
	// LineBreak separates the lines of a text.
	LineBreak = "\n"
)

// FieldError is an error of a field of cut.json; Field is its path ("segments[3].to").
type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string {
	return e.Field + ": " + e.Message
}

// Validate checks cut.json against transcript.json and returns all the errors found (*FieldError), nil if the cut is
// valid: the version, the ids, from ≤ to, the segments not overlapping, the length of the reel by words, the texts
// (lines, lengths, upper case, forbidden and invisible characters), the enums and the zooms, the subtitles (from and to
// in the words of their part, a continuous piece of them in the reel order — across joints too —, the teaser ones
// first, in the reel order and not overlapping within the part), the titles (kept words, not overlapping each other nor the
// hook).
func Validate(cut *Cut, t *Transcript) []error {
	v := validator{cut: cut, t: t}

	v.checkVersion()
	v.checkOpening()
	v.checkSegments()
	v.buildReel()
	v.checkSubtitles()
	v.checkTitles()

	return v.errs
}

// ReelLength is the length of the reel by its words, seconds: the teaser (with TeaserOpeningVariant) and the
// segments, each from the start of its first word to the end of its last one. Spans with unknown ids are skipped.
func ReelLength(cut *Cut, t *Transcript) float64 {
	total := 0.0

	for _, s := range reelSpans(cut) {
		from, okFrom := t.WordIndex(s.From)
		to, okTo := t.WordIndex(s.To)

		if okFrom && okTo && from <= to {
			total += t.SpanDuration(from, to)
		}
	}

	return total
}

// reelSpans are the spans of the reel in its order: the teaser first.
func reelSpans(cut *Cut) []Span {
	spans := make([]Span, 0, len(cut.Segments)+1)
	if cut.Opening.Variant == TeaserOpeningVariant && cut.Opening.Teaser != nil {
		spans = append(spans, *cut.Opening.Teaser)
	}

	for _, s := range cut.Segments {
		spans = append(spans, s.Span())
	}

	return spans
}

// wordRange is the indexes of the words from..to, both included.
type wordRange struct {
	from, to int
}

// reelWord is a word in the reel by the words: the times are seconds of the reel, each part from the start of its
// first word to the end of its last one.
type reelWord struct {
	index      int
	main       bool
	start, end float64
}

type validator struct {
	cut  *Cut
	t    *Transcript
	errs []error

	teaser   *wordRange
	segments []wordRange
	// partsOK: the teaser and all the segments resolved; the reel is built only then.
	partsOK bool
	reel    []reelWord
	kept    map[int]bool
	// mainPositions and teaserPositions are the positions of the words in the main part and in the teaser (a word is at
	// most once in each: the segments do not overlap).
	mainPositions, teaserPositions map[int]int
	// mainStart is the time the main part starts at (the end of the teaser).
	mainStart float64
	// cursor is the position in its part after the last placed subtitle of the part.
	cursor map[SubtitlePart]int
	// mainSubtitles: a subtitle of the main part was seen (the teaser ones must come before).
	mainSubtitles bool
}

func (v *validator) failf(field, format string, args ...any) {
	v.errs = append(v.errs, &FieldError{Field: field, Message: fmt.Sprintf(format, args...)})
}

func (v *validator) checkVersion() {
	if v.cut.Version != CutVersion {
		v.failf("version", "unsupported version %d, want %d", v.cut.Version, CutVersion)
	}
}

func (v *validator) checkOpening() {
	o := &v.cut.Opening
	v.partsOK = true

	switch o.Variant {
	case TeaserOpeningVariant:
		if o.Teaser == nil {
			v.failf("opening.teaser", "required with variant %q", TeaserOpeningVariant)
			v.partsOK = false

			break
		}

		if r, ok := v.resolve("opening.teaser", *o.Teaser); ok {
			v.teaser = &r
		} else {
			v.partsOK = false
		}
	case HookOpeningVariant:
		if o.Teaser != nil {
			v.failf("opening.teaser", "not allowed with variant %q", HookOpeningVariant)
		}

		if o.Hook == nil {
			v.failf("opening.hook", "required with variant %q", HookOpeningVariant)
		}
	default:
		v.failf("opening.variant", "%q is not one of %q, %q", o.Variant, TeaserOpeningVariant, HookOpeningVariant)
		v.partsOK = false
	}

	if o.Hook != nil {
		v.checkHook(o.Hook)
	}
}

func (v *validator) checkHook(h *Hook) {
	if len(h.Lines) == 0 || len(h.Lines) > MaxHookLines {
		v.failf("opening.hook.lines", "%d lines, want 1–%d", len(h.Lines), MaxHookLines)
	}

	for i, line := range h.Lines {
		v.checkLine("opening.hook.lines["+strconv.Itoa(i)+"]", line, MaxHookLineRunes, true)
	}

	switch h.Animation {
	case SelectBoxHookAnimation, TypewriterHookAnimation, NoneHookAnimation:
	default:
		v.failf("opening.hook.animation", "%q is not one of %q, %q, %q",
			h.Animation, SelectBoxHookAnimation, TypewriterHookAnimation, NoneHookAnimation)
	}

	v.checkZoom("opening.hook.zoom", h.Zoom)
}

func (v *validator) checkSegments() {
	if len(v.cut.Segments) == 0 {
		v.failf("segments", "no segments")
		v.partsOK = false

		return
	}

	type indexed struct {
		r wordRange
		i int
	}

	resolved := make([]indexed, 0, len(v.cut.Segments))

	for i, s := range v.cut.Segments {
		field := indexField("segments", i)
		v.checkZoom(field+".zoom", s.Zoom)

		r, ok := v.resolve(field, s.Span())
		if !ok {
			v.partsOK = false

			continue
		}

		v.segments = append(v.segments, r)
		resolved = append(resolved, indexed{r: r, i: i})
	}

	slices.SortFunc(resolved, func(a, b indexed) int { return cmp.Compare(a.r.from, b.r.from) })

	for k := 1; k < len(resolved); k++ {
		prev, next := resolved[k-1], resolved[k]
		if next.r.from <= prev.r.to {
			v.failf(indexField("segments", next.i), "overlaps segments[%d] (%s..%s)",
				prev.i, WordID(prev.r.from), WordID(prev.r.to))
		}
	}
}

// buildReel lays out the words of the reel by the words and checks its length.
func (v *validator) buildReel() {
	if !v.partsOK {
		return
	}

	v.kept, v.mainPositions, v.teaserPositions = make(map[int]bool), make(map[int]int), make(map[int]int)
	v.cursor = make(map[SubtitlePart]int)
	offset := 0.0

	mainCount := 0

	add := func(r wordRange, main bool) {
		positions, count := v.teaserPositions, new(int)
		if main {
			positions, count = v.mainPositions, &mainCount
		}

		base := v.t.Words[r.from].Start
		for i := r.from; i <= r.to; i++ {
			w := v.t.Words[i]
			v.reel = append(v.reel, reelWord{index: i, main: main, start: offset + w.Start - base, end: offset + w.End - base})
			v.kept[i] = true
			// The first place of a word: a word is twice only in overlapping segments, an error already.
			if _, seen := positions[i]; !seen {
				positions[i] = *count
			}

			*count++
		}

		offset += v.t.SpanDuration(r.from, r.to)
	}

	if v.teaser != nil {
		add(*v.teaser, false)
		v.mainStart = offset
	}

	for _, r := range v.segments {
		add(r, true)
	}

	if offset < MinReelDuration || offset > MaxReelDuration {
		v.failf("segments", "the reel is %.1f s by its words, want %.0f–%.0f s", offset, MinReelDuration, MaxReelDuration)
	}
}

func (v *validator) checkSubtitles() {
	switch v.cut.SubtitleReveal {
	case WordsSubtitleReveal, PhraseSubtitleReveal:
	default:
		v.failf("subtitle_reveal", "%q is not one of %q, %q", v.cut.SubtitleReveal, WordsSubtitleReveal, PhraseSubtitleReveal)
	}

	for i := range v.cut.Subtitles {
		v.checkSubtitle(i)
	}
}

// checkSubtitle checks a subtitle: its text, its part and its words — from..to is a continuous piece of the words of
// its part in the order of the reel (across the joints of the segments too), after the previous subtitle of the part;
// the subtitles of the teaser go first.
func (v *validator) checkSubtitle(i int) {
	s := &v.cut.Subtitles[i]
	field := indexField("subtitles", i)

	v.checkText(field+".text", s.Text, false)

	from, okFrom := v.word(field+".from", s.From)
	to, okTo := v.word(field+".to", s.To)

	part := s.Part
	if part == DefaultSubtitlePart {
		part = MainSubtitlePart
	}

	switch {
	case part != MainSubtitlePart && part != TeaserSubtitlePart:
		v.failf(field+".part", "%q is not one of %q, %q", s.Part, TeaserSubtitlePart, MainSubtitlePart)

		return
	case part == TeaserSubtitlePart && v.cut.Opening.Variant != TeaserOpeningVariant:
		v.failf(field+".part", "the reel has no teaser (opening.variant %q)", v.cut.Opening.Variant)

		return
	case part == TeaserSubtitlePart && v.mainSubtitles:
		v.failf(field+".part", "the subtitles of the teaser go before the subtitles of the main part")
	case part == MainSubtitlePart:
		v.mainSubtitles = true
	}

	if !okFrom || !okTo || !v.partsOK {
		return
	}

	v.placeSubtitle(field, part, from, to)
}

// placeSubtitle finds the words from and to of a subtitle in the words of its part, after the previous subtitle of it.
func (v *validator) placeSubtitle(field string, part SubtitlePart, from, to int) {
	positions := v.mainPositions
	if part == TeaserSubtitlePart {
		positions = v.teaserPositions
	}

	pf, okFrom := positions[from]
	if !okFrom {
		v.failf(field+".from", "%s is not in the %s part", WordID(from), part)
	}

	pt, okTo := positions[to]
	if !okTo {
		v.failf(field+".to", "%s is not in the %s part", WordID(to), part)
	}

	if !okFrom || !okTo {
		return
	}

	if pf > pt {
		v.failf(field, "from %s is after to %s in the reel", WordID(from), WordID(to))

		return
	}

	if pf < v.cursor[part] {
		v.failf(field, "the words %s..%s overlap a previous subtitle of the %s part or are out of the reel order",
			WordID(from), WordID(to), part)

		return
	}

	v.cursor[part] = pt + 1
}

// titleSpan is the reel positions a title is shown over, both included.
type titleSpan struct {
	i, at, until int
}

func (v *validator) checkTitles() {
	spans := make([]titleSpan, 0, len(v.cut.Titles))

	for i := range v.cut.Titles {
		if s, ok := v.checkTitle(i); ok {
			spans = append(spans, s)
		}
	}

	slices.SortFunc(spans, func(a, b titleSpan) int { return cmp.Compare(a.at, b.at) })

	for k := 1; k < len(spans); k++ {
		if spans[k].at <= spans[k-1].until {
			v.failf(indexField("titles", spans[k].i), "overlaps titles[%d]: one title at a time", spans[k-1].i)
		}
	}
}

// checkTitle checks a title and places it in the reel; ok false if it cannot be placed.
func (v *validator) checkTitle(i int) (titleSpan, bool) {
	title := &v.cut.Titles[i]
	field := indexField("titles", i)

	v.checkText(field+".text", title.Text, true)

	switch title.Kind {
	case SectionTitleKind, ItemTitleKind, CTATitleKind:
	default:
		v.failf(field+".kind", "%q is not one of %q, %q, %q", title.Kind, SectionTitleKind, ItemTitleKind, CTATitleKind)
	}

	switch title.Place {
	case DefaultTitlePlace, AboveTitlePlace, BelowTitlePlace:
	default:
		v.failf(field+".place", "%q is not one of %q, %q", title.Place, AboveTitlePlace, BelowTitlePlace)
	}

	at, okAt := v.word(field+".at", title.At)
	until, okUntil := len(v.t.Words), true

	if title.Until != UntilEnd {
		until, okUntil = v.word(field+".until", title.Until)
	}

	if !okAt || !okUntil || !v.partsOK {
		return titleSpan{}, false
	}

	return v.placeTitle(field, i, at, until)
}

// placeTitle finds the positions of the words at and until (len(Words): the end) of a title in the reel.
func (v *validator) placeTitle(field string, i, at, until int) (titleSpan, bool) {
	pa, ok := v.position(at)
	if !ok {
		v.failf(field+".at", "%s is not in the kept segments or the teaser", WordID(at))

		return titleSpan{}, false
	}

	pu := len(v.reel) - 1
	if until < len(v.t.Words) {
		if !v.kept[until] {
			v.failf(field+".until", "%s is not in the kept segments or the teaser", WordID(until))

			return titleSpan{}, false
		}

		if pu, ok = v.positionFrom(until, pa); !ok {
			v.failf(field+".until", "%s is before the word at %s in the reel", WordID(until), WordID(at))

			return titleSpan{}, false
		}
	}

	if v.cut.Opening.Hook != nil {
		hookEnd := v.mainStart + HookMaxDuration
		if v.reel[pa].start < hookEnd && v.reel[pu].end > v.mainStart {
			v.failf(field+".at", "shown during the hook (the first %.1f s of the main part, %.1f–%.1f s of the reel)",
				HookMaxDuration, v.mainStart, hookEnd)
		}
	}

	return titleSpan{i: i, at: pa, until: pu}, true
}

// position is the reel position of a word: in the main part if it is there, else in the teaser.
func (v *validator) position(index int) (int, bool) {
	teaser, found := 0, false

	for p, w := range v.reel {
		if w.index != index {
			continue
		}

		if w.main {
			return p, true
		}

		if !found {
			teaser, found = p, true
		}
	}

	return teaser, found
}

// positionFrom is the first reel position of a word at or after from.
func (v *validator) positionFrom(index, from int) (int, bool) {
	for p := from; p < len(v.reel); p++ {
		if v.reel[p].index == index {
			return p, true
		}
	}

	return 0, false
}

// resolve finds the words of a span; ok false (with the errors) if an id is unknown or from is after to.
func (v *validator) resolve(field string, s Span) (wordRange, bool) {
	from, okFrom := v.word(field+".from", s.From)
	to, okTo := v.word(field+".to", s.To)

	if !okFrom || !okTo {
		return wordRange{}, false
	}

	if from > to {
		v.failf(field, "from %s is after to %s", s.From, s.To)

		return wordRange{}, false
	}

	return wordRange{from: from, to: to}, true
}

// word is the index of the word with the id; ok false (with the error) if there is none.
func (v *validator) word(field, id string) (int, bool) {
	if id == "" {
		v.failf(field, "missing word id")

		return 0, false
	}

	i, ok := v.t.WordIndex(id)
	if !ok {
		v.failf(field, "%s not in transcript", id)
	}

	return i, ok
}

func (v *validator) checkZoom(field string, zoom float64) {
	if math.IsNaN(zoom) || zoom < MinZoom || zoom > MaxZoom {
		v.failf(field, "%g is out of %.1f–%.1f", zoom, MinZoom, MaxZoom)
	}
}

// checkText checks a subtitle or a title: 1..MaxTextLines lines of at most MaxTextLineRunes.
func (v *validator) checkText(field, text string, upper bool) {
	lines := strings.Split(text, LineBreak)
	if len(lines) > MaxTextLines {
		v.failf(field, "%d lines, want at most %d", len(lines), MaxTextLines)
	}

	for i, line := range lines {
		name := field
		if len(lines) > 1 {
			name = field + " line " + strconv.Itoa(i+1)
		}

		v.checkLine(name, line, MaxTextLineRunes, upper)
	}
}

// checkLine checks a line of a text: not empty, at most maxRunes, no forbidden or invisible characters, upper case.
func (v *validator) checkLine(field, line string, maxRunes int, upper bool) {
	if strings.TrimSpace(line) == "" {
		v.failf(field, "empty")

		return
	}

	if n := utf8.RuneCountInString(line); n > maxRunes {
		v.failf(field, "%d characters, want at most %d", n, maxRunes)
	}

	if strings.ContainsAny(line, ForbiddenChars) {
		v.failf(field, "has a forbidden character, one of %s", ForbiddenChars)
	}

	if strings.IndexFunc(line, invisible) >= 0 {
		v.failf(field, "has a control or invisible character")
	}

	if upper && line != strings.ToUpper(line) {
		v.failf(field, "must be upper case")
	}
}

// invisible: a control or format character (zero-width space, joiners, direction marks), or a space other than the
// plain one.
func invisible(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || (unicode.IsSpace(r) && r != ' ') || r == utf8.RuneError
}

func indexField(name string, i int) string {
	return name + "[" + strconv.Itoa(i) + "]"
}
