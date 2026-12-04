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
	// MaxHookLines and MaxHookLineRunes bound the hook: 0..MaxHookLines lines, upper case (none: the hook is the
	// speech with its subtitles, W2.2).
	MaxHookLines     = 3
	MaxHookLineRunes = 28
	// MaxTextLines and MaxTextLineRunes bound a subtitle and a title ("\n" breaks the line); a topic title has up to
	// MaxTopicLines lines.
	MaxTextLines     = 2
	MaxTextLineRunes = 32
	MaxTopicLines    = 3
	// MinTopicShown: the topic title is shown at least this long, seconds (by the words, from the end of the hook).
	MinTopicShown = 1.5
	// HookMinDuration and HookMaxDuration: the hook is shown from the start of the main part to the end of its word
	// opening.hook.until, within these (HookDuration); a title starts after that word and not before HookMinDuration.
	HookMinDuration = 2.0
	HookMaxDuration = 3.5
	// HookPhraseSlack: the phrase of the hook (to the end of opening.hook.until) ends at most this long after the
	// longest hook, so the hook shows it.
	HookPhraseSlack = 0.5
	// ForbiddenChars are not allowed in any text of the reel (ASS markup).
	ForbiddenChars = `{}\<>`
	// LineBreak separates the lines of a text.
	LineBreak = "\n"

	// timeEpsilon absorbs the float noise of the sums of word times, seconds.
	timeEpsilon = 1e-9
)

// HookDuration is how long the hook is shown when its phrase (opening.hook.until) ends spoken seconds after the start of
// the main part: spoken within HookMinDuration..HookMaxDuration. reel render shows it so.
func HookDuration(spoken float64) float64 {
	return min(max(spoken, HookMinDuration), HookMaxDuration)
}

// FieldError is an error of a field of cut.json; Field is its path ("segments[3].to").
type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string {
	return e.Field + ": " + e.Message
}

// Validate checks cut.json against transcript.json and returns all the errors found (*FieldError), nil if the cut is
// valid: the version, the ids, from ≤ to, the segments not overlapping, the length of the reel by words, the hook
// (required; until — a word of the main part; no lines — no animation and no speed lines), the texts (lines, lengths,
// upper case, forbidden and invisible characters), the enums and the zooms, the subtitles (from and to in the words of
// their part, a continuous piece of them in the reel order — across joints too —, the teaser ones first, in the reel
// order and not overlapping within the part), the titles (on the words of the main part, in the reel order, one at a
// time, after the phrase of the hook and not before HookMinDuration into the main part; one topic at most, the first
// of them, shown at least MinTopicShown from the end of the hook).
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
		spans = append(spans, cut.Opening.Teaser.Span())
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

// reelWord is a word of a part of the reel by the words: the times are seconds of the reel, each piece from the start
// of its first word to the end of its last one.
type reelWord struct {
	index      int
	start, end float64
}

// partWords are the words of a part of the reel (the teaser or the main part) in the reel order, with the positions of
// the words in it (a word is at most once in a part: the segments do not overlap).
type partWords struct {
	words     []reelWord
	positions map[int]int
}

func (p *partWords) add(index int, start, end float64) {
	// The first place of a word: a word is twice only in overlapping segments, an error already.
	if _, seen := p.positions[index]; !seen {
		p.positions[index] = len(p.words)
	}

	p.words = append(p.words, reelWord{index: index, start: start, end: end})
}

type validator struct {
	cut  *Cut
	t    *Transcript
	errs []error

	teaserRange *wordRange
	segments    []wordRange
	// partsOK: the teaser and all the segments resolved; the parts are laid out only then.
	partsOK      bool
	teaser, main partWords
	// mainStart is the time the main part starts at (the end of the teaser).
	mainStart float64
	// hookUntil is the position of opening.hook.until in the main part, -1 if unknown.
	hookUntil int
	// cursor is the position in its part after the last placed subtitle of the part.
	cursor map[SubtitlePart]int
	// mainSubtitles: a subtitle of the main part was seen (the teaser ones must come before).
	mainSubtitles bool
	// titleAt and titleUntil are the positions of the previous placed title and the latest end among the placed ones
	// (titleUntilOf: its index); titlePlaced — a title was placed.
	titleAt, titleUntil, titleUntilOf int
	titlePlaced                       bool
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

		if o.Teaser.Zoom != 0 {
			v.checkZoom("opening.teaser.zoom", o.Teaser.Zoom)
		}

		if r, ok := v.resolve("opening.teaser", o.Teaser.Span()); ok {
			v.teaserRange = &r
		} else {
			v.partsOK = false
		}
	case HookOpeningVariant:
		if o.Teaser != nil {
			v.failf("opening.teaser", "not allowed with variant %q", HookOpeningVariant)
		}
	default:
		v.failf("opening.variant", "%q is not one of %q, %q", o.Variant, TeaserOpeningVariant, HookOpeningVariant)
		v.partsOK = false
	}

	if o.Hook == nil {
		v.failf("opening.hook", "required")

		return
	}

	v.checkHook(o.Hook)
}

func (v *validator) checkHook(h *Hook) {
	if len(h.Lines) > MaxHookLines {
		v.failf("opening.hook.lines", "%d lines, want 0–%d", len(h.Lines), MaxHookLines)
	}

	for i, line := range h.Lines {
		v.checkLine("opening.hook.lines["+strconv.Itoa(i)+"]", line, MaxHookLineRunes, true)
	}

	// A hook without lines has no coloured text: nothing to animate, no speed lines towards it.
	switch {
	case h.Animation != SelectBoxHookAnimation && h.Animation != TypewriterHookAnimation &&
		h.Animation != NoneHookAnimation:
		v.failf("opening.hook.animation", "%q is not one of %q, %q, %q",
			h.Animation, SelectBoxHookAnimation, TypewriterHookAnimation, NoneHookAnimation)
	case len(h.Lines) == 0 && h.Animation != NoneHookAnimation:
		v.failf("opening.hook.animation", "%q with no lines, want %q", h.Animation, NoneHookAnimation)
	}

	if len(h.Lines) == 0 && h.SpeedLines {
		v.failf("opening.hook.speed_lines", "true with no lines, want false")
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

	// Against the segment reaching furthest among the earlier ones: w0..w30 overlaps both w5..w6 and w10..w12.
	for k, furthest := 1, 0; k < len(resolved); k++ {
		prev, next := resolved[furthest], resolved[k]
		if next.r.from <= prev.r.to {
			v.failf(indexField("segments", next.i), "overlaps segments[%d] (%s..%s)",
				prev.i, WordID(prev.r.from), WordID(prev.r.to))
		}

		if next.r.to > prev.r.to {
			furthest = k
		}
	}
}

// buildReel lays out the words of the teaser and of the main part by the words and checks the length of the reel and
// the end of the hook.
func (v *validator) buildReel() {
	v.hookUntil = -1
	v.cursor = make(map[SubtitlePart]int)
	v.teaser.positions, v.main.positions = make(map[int]int), make(map[int]int)

	if !v.partsOK {
		return
	}

	offset := 0.0

	add := func(part *partWords, r wordRange) {
		base := v.t.Words[r.from].Start
		for i := r.from; i <= r.to; i++ {
			w := v.t.Words[i]
			part.add(i, offset+w.Start-base, offset+w.End-base)
		}

		offset += v.t.SpanDuration(r.from, r.to)
	}

	if v.teaserRange != nil {
		add(&v.teaser, *v.teaserRange)
		v.mainStart = offset
	}

	for _, r := range v.segments {
		add(&v.main, r)
	}

	if offset < MinReelDuration || offset > MaxReelDuration {
		v.failf("segments", "the reel is %.1f s by its words, want %.0f–%.0f s", offset, MinReelDuration, MaxReelDuration)
	}

	v.checkHookUntil()
}

// checkHookUntil checks opening.hook.until: a word of the main part.
func (v *validator) checkHookUntil() {
	h := v.cut.Opening.Hook
	if h == nil {
		return
	}

	until, ok := v.word("opening.hook.until", h.Until)
	if !ok {
		return
	}

	p, ok := v.main.positions[until]
	if !ok {
		v.failf("opening.hook.until", "%s is not in the main part", h.Until)

		return
	}

	if end := v.main.words[p].end - v.mainStart; end > HookMaxDuration+HookPhraseSlack+timeEpsilon {
		v.failf("opening.hook.until", "%s ends %.1f s into the main part: the phrase of the hook must end within %.1f s",
			h.Until, end, HookMaxDuration+HookPhraseSlack)
	}

	v.hookUntil = p
}

func (v *validator) checkSubtitles() {
	switch v.cut.SubtitleReveal {
	case DefaultSubtitleReveal, WordsSubtitleReveal, PhraseSubtitleReveal:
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

	v.checkText(field+".text", s.Text, MaxTextLines, false)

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
// The cursor only moves forward, so a subtitle overlapping any earlier one is found.
func (v *validator) placeSubtitle(field string, part SubtitlePart, from, to int) {
	words := &v.main
	if part == TeaserSubtitlePart {
		words = &v.teaser
	}

	pf, okFrom := words.positions[from]
	if !okFrom {
		v.failf(field+".from", "%s is not in the %s part", WordID(from), part)
	}

	pt, okTo := words.positions[to]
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

func (v *validator) checkTitles() {
	for i := range v.cut.Titles {
		v.checkTitle(i)
	}
}

// checkTitle checks a title and places it in the main part.
func (v *validator) checkTitle(i int) {
	title := &v.cut.Titles[i]
	field := indexField("titles", i)

	lines := MaxTextLines

	switch title.Kind {
	case TopicTitleKind:
		lines = MaxTopicLines
		v.checkTopic(field, i)
	case SectionTitleKind, ItemTitleKind, CTATitleKind:
	default:
		v.failf(field+".kind", "%q is not one of %q, %q, %q, %q", title.Kind, TopicTitleKind, SectionTitleKind,
			ItemTitleKind, CTATitleKind)
	}

	v.checkText(field+".text", title.Text, lines, true)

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
		return
	}

	v.placeTitle(field, i, at, until)
}

// checkTopic: the topic title is the first of the titles, and there is one at most.
func (v *validator) checkTopic(field string, i int) {
	if i > 0 {
		v.failf(field+".kind", "%q goes first among the titles", TopicTitleKind)
	}

	for k := range i {
		if v.cut.Titles[k].Kind == TopicTitleKind {
			v.failf(field+".kind", "one %q title at most: titles[%d] is one", TopicTitleKind, k)

			return
		}
	}
}

// placeTitle finds the words at and until (len(Words): the end) of a title in the main part and checks it against the
// hook and the previous titles.
func (v *validator) placeTitle(field string, i, at, until int) {
	pa, okAt := v.main.positions[at]
	if !okAt {
		v.failf(field+".at", "%s is not in the main part", WordID(at))
	}

	pu, okUntil := len(v.main.words)-1, true
	if until < len(v.t.Words) {
		if pu, okUntil = v.main.positions[until]; !okUntil {
			v.failf(field+".until", "%s is not in the main part", WordID(until))
		}
	}

	if !okAt || !okUntil {
		return
	}

	if pu < pa {
		v.failf(field+".until", "%s is before the word at %s in the reel", WordID(until), WordID(at))

		return
	}

	v.checkTitleHook(field, at, pa, v.cut.Titles[i].Kind == TopicTitleKind)
	v.checkTitleOrder(field, i, pa, pu)

	if v.cut.Titles[i].Kind == TopicTitleKind {
		v.checkTopicShown(field, pa, pu)
	}
}

// checkTopicShown: the topic title is shown at least MinTopicShown by the words — from the sound of its word at, not
// before the end of the hook (render shows it so), to the end of its word until.
func (v *validator) checkTopicShown(field string, pa, pu int) {
	start := v.main.words[pa].start
	if v.hookUntil >= 0 {
		start = max(start, v.mainStart+HookDuration(v.main.words[v.hookUntil].end-v.mainStart))
	}

	if shown := v.main.words[pu].end - start; shown < MinTopicShown-timeEpsilon {
		v.failf(field+".until", "the topic is shown %.1f s after the hook, want at least %.1f s", max(shown, 0),
			MinTopicShown)
	}
}

// checkTitleHook: a title starts after the phrase of the hook (opening.hook.until) and at least HookMinDuration
// into the main part, so it is never shown with the hook; a topic may start on a word still under the hook — it is
// shown from the end of the hook (right after it).
func (v *validator) checkTitleHook(field string, at, pa int, topic bool) {
	if v.hookUntil >= 0 && pa <= v.hookUntil {
		v.failf(field+".at", "%s is not after the phrase of the hook (opening.hook.until %s)",
			WordID(at), v.cut.Opening.Hook.Until)

		return
	}

	if topic {
		return
	}

	if into := v.main.words[pa].start - v.mainStart; into < HookMinDuration-timeEpsilon {
		v.failf(field+".at", "%s starts %.1f s into the main part, during the hook (at least %.1f s)",
			WordID(at), into, HookMinDuration)
	}
}

// checkTitleOrder: the titles go in the reel order and one at a time (against the latest end among the previous ones).
func (v *validator) checkTitleOrder(field string, i, pa, pu int) {
	defer func() {
		if !v.titlePlaced || pu > v.titleUntil {
			v.titleUntil, v.titleUntilOf = pu, i
		}

		v.titleAt, v.titlePlaced = pa, true
	}()

	if !v.titlePlaced {
		return
	}

	if pa < v.titleAt {
		v.failf(field+".at", "before the previous title in the reel: titles go in the reel order")

		return
	}

	if pa <= v.titleUntil {
		v.failf(field, "overlaps titles[%d]: one title at a time", v.titleUntilOf)
	}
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

// checkText checks a subtitle or a title: 1..maxLines lines of at most MaxTextLineRunes.
func (v *validator) checkText(field, text string, maxLines int, upper bool) {
	lines := strings.Split(text, LineBreak)
	if len(lines) > maxLines {
		v.failf(field, "%d lines, want at most %d", len(lines), maxLines)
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
