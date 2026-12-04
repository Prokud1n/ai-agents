package reel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// Synthetic words: word i sounds from 0.6·i to 0.6·i + 0.5, so the words a..b last 0.6·(b−a) + 0.5 s.
const (
	unknownID  = "w999"
	teaserText = "тизер"
	langRU     = "ru"
	fps30      = "30/1"

	w0, w2, w3, w4, w9      = "w0", "w2", "w3", "w4", "w9"
	w5, w6, w12, w31, w32   = "w5", "w6", "w12", "w31", "w32"
	w20, w25, w29, w30, w33 = "w20", "w25", "w29", "w30", "w33"
	w11, w8                 = "w11", "w8"
	topicTitle              = "ТЕМА"

	testWords     = 40
	testWordStep  = 0.6
	testWordSound = 0.5
)

func testTranscript() *Transcript {
	r := &transcription.Result{Language: langRU, Duration: testWords * testWordStep}
	for i := range testWords {
		start := float64(i) * testWordStep
		r.Words = append(r.Words, transcription.Word{Word: "слово", Start: start, End: start + testWordSound})
	}

	return NewTranscript(r)
}

// validCut: the hook, two segments (5.9 s each), three subtitles and two titles after the hook.
func validCut() *Cut {
	return &Cut{
		Version: CutVersion,
		Opening: Opening{
			Variant: HookOpeningVariant,
			Hook: &Hook{
				Lines: []string{"ПРОВЕРКА ХУКА", "ВТОРАЯ СТРОКА"}, Until: w2, Animation: SelectBoxHookAnimation, Zoom: 1.0,
			},
		},
		Segments: []CutSegment{{From: w0, To: w9, Zoom: 1.0}, {From: w20, To: w29, Zoom: 1.3}},
		Subtitles: []Subtitle{
			{Text: "первая строка\nвторая", From: w0, To: w3},
			{Text: "дальше", From: w4, To: w9},
			{Text: "после выреза", From: w20, To: w25},
		},
		SubtitleReveal: WordsSubtitleReveal,
		Titles: []Title{
			{Text: "РАЗДЕЛ 1", Kind: SectionTitleKind, At: w20, Until: w25, Place: AboveTitlePlace},
			{Text: "ССЫЛКИ\nВ ОПИСАНИИ", Kind: CTATitleKind, At: "w27", Until: UntilEnd},
		},
		Notes: "заметка",
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		cut        func(c *Cut)
		transcript func(tr *Transcript)
		expected   []string
	}{
		{name: "valid hook", cut: func(*Cut) {}},
		{
			name: "valid teaser repeating words of a segment: a main subtitle on words of the teaser too",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w2, To: w4}
				c.Subtitles = append([]Subtitle{{Text: teaserText, From: w2, To: w4, Part: TeaserSubtitlePart}}, c.Subtitles...)
				c.Subtitles[1].Part = MainSubtitlePart
				c.SubtitleReveal = PhraseSubtitleReveal
				c.Titles[0].Place = BelowTitlePlace
			},
		},
		{
			name: "valid teaser with the hook, segments reordered",
			cut: func(c *Cut) {
				c.Opening.Variant = TeaserOpeningVariant
				c.Opening.Teaser = &Teaser{From: w30, To: w33, Zoom: 1.3}
				c.Opening.Hook.Until = w20
				c.Segments = []CutSegment{{From: w20, To: w29, Zoom: 1.6}, {From: w0, To: w9, Zoom: 1.0}}
				c.Subtitles = []Subtitle{
					{Text: teaserText, From: w30, To: w31, Part: TeaserSubtitlePart},
					{Text: "тизер дальше", From: w32, To: w33, Part: TeaserSubtitlePart},
					{Text: "куски", From: w20, To: w25},
					// Across the joint of the reordered segments: w29 is followed by w0 in the reel.
					{Text: "через стык", From: "w28", To: w2},
				}
				c.Titles = []Title{{Text: "КОНЕЦ", Kind: ItemTitleKind, At: w2, Until: UntilEnd}}
			},
		},
		{name: "version", cut: func(c *Cut) { c.Version = 2 }, expected: []string{"version: unsupported version 2, want 1"}},
		{
			name:     "variant",
			cut:      func(c *Cut) { c.Opening.Variant = "intro" },
			expected: []string{`opening.variant: "intro" is not one of`},
		},
		{
			name:     "teaser missing",
			cut:      func(c *Cut) { c.Opening.Variant = TeaserOpeningVariant },
			expected: []string{`opening.teaser: required with variant "teaser"`},
		},
		{
			name:     "teaser with the hook variant",
			cut:      func(c *Cut) { c.Opening.Teaser = &Teaser{From: w30, To: w31} },
			expected: []string{`opening.teaser: not allowed with variant "hook"`},
		},
		{
			name: "teaser unknown word",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w30, To: "w99"}
			},
			expected: []string{"opening.teaser.to: w99 not in transcript"},
		},
		{
			name: "teaser zoom",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w30, To: w31, Zoom: 2}
			},
			expected: []string{"opening.teaser.zoom: 2 is out of 1.0–1.6"},
		},
		{
			name:     "hook missing",
			cut:      func(c *Cut) { c.Opening.Hook = nil },
			expected: []string{"opening.hook: required"},
		},
		{
			name:     "hook lines",
			cut:      func(c *Cut) { c.Opening.Hook.Lines = []string{"А", "Б", "В", "Г"} },
			expected: []string{"opening.hook.lines: 4 lines, want 0–3"},
		},
		{
			name: "valid hook without lines: the speech with its subtitles",
			cut: func(c *Cut) {
				c.Opening.Hook.Lines, c.Opening.Hook.Animation, c.Opening.Hook.Zoom = nil, NoneHookAnimation, 1.3
			},
		},
		{
			name: "hook without lines animated, with speed lines",
			cut: func(c *Cut) {
				c.Opening.Hook.Lines, c.Opening.Hook.Animation, c.Opening.Hook.SpeedLines = []string{}, TypewriterHookAnimation, true
			},
			expected: []string{
				`opening.hook.animation: "typewriter" with no lines, want "none"`,
				"opening.hook.speed_lines: true with no lines, want false",
			},
		},
		{
			name: "valid topic first, three lines",
			cut: func(c *Cut) {
				c.Titles = append([]Title{{Text: "ПОЧЕМУ ПЛАНКА\nНЕ РАБОТАЕТ\nУ НОВИЧКОВ", Kind: TopicTitleKind, At: w5,
					Until: w9}}, c.Titles...)
			},
		},
		{
			name: "topic not first, two topics",
			cut: func(c *Cut) {
				c.Titles = []Title{
					{Text: topicTitle, Kind: TopicTitleKind, At: w5, Until: w9},
					{Text: "РАЗДЕЛ 1", Kind: SectionTitleKind, At: w20, Until: w25},
					{Text: "ТЕМА 2", Kind: TopicTitleKind, At: "w27", Until: UntilEnd},
				}
			},
			expected: []string{
				`titles[2].kind: "topic" goes first among the titles`,
				`titles[2].kind: one "topic" title at most: titles[0] is one`,
			},
		},
		{
			name: "topic of four lines",
			cut: func(c *Cut) {
				c.Titles[0] = Title{Text: "А\nБ\nВ\nГ", Kind: TopicTitleKind, At: w20, Until: w25}
			},
			expected: []string{"titles[0].text: 4 lines, want at most 3"},
		},
		{
			name:     "section of three lines",
			cut:      func(c *Cut) { c.Titles[0].Text = "А\nБ\nВ" },
			expected: []string{"titles[0].text: 3 lines, want at most 2"},
		},
		{
			// It starts on a word still under the hook (1.8 s into the main part): shown from the end of the hook.
			name: "valid topic right after the hook",
			cut:  func(c *Cut) { c.Titles[0] = Title{Text: topicTitle, Kind: TopicTitleKind, At: w3, Until: w9} },
		},
		{
			name:     "topic on the phrase of the hook",
			cut:      func(c *Cut) { c.Titles[0] = Title{Text: topicTitle, Kind: TopicTitleKind, At: w2, Until: w9} },
			expected: []string{"titles[0].at: w2 is not after the phrase of the hook (opening.hook.until w2)"},
		},
		{
			// From the end of the hook (2.0 s) to the end of w3 (2.3 s).
			name:     "topic shown too short",
			cut:      func(c *Cut) { c.Titles[0] = Title{Text: topicTitle, Kind: TopicTitleKind, At: w3, Until: w3} },
			expected: []string{"titles[0].until: the topic is shown 0.3 s after the hook, want at least 1.5 s"},
		},
		{
			name:     "hook without lines and without an animation: one error",
			cut:      func(c *Cut) { c.Opening.Hook.Lines, c.Opening.Hook.Animation = nil, "" },
			expected: []string{`opening.hook.animation: "" is not one of`},
		},
		{
			name:     "hook line too long",
			cut:      func(c *Cut) { c.Opening.Hook.Lines[1] = "ОЧЕНЬ ДЛИННАЯ СТРОКА ХУКА ТУТ" },
			expected: []string{"opening.hook.lines[1]: 29 characters, want at most 28"},
		},
		{
			name:     "hook line lower case",
			cut:      func(c *Cut) { c.Opening.Hook.Lines[0] = "Строка" },
			expected: []string{"opening.hook.lines[0]: must be upper case"},
		},
		{
			name:     "hook line markup",
			cut:      func(c *Cut) { c.Opening.Hook.Lines[0] = "ХУК {Б}" },
			expected: []string{"opening.hook.lines[0]: has a forbidden character"},
		},
		{
			name:     "hook line invisible",
			cut:      func(c *Cut) { c.Opening.Hook.Lines[0] = "ХУК\u200bХУК" },
			expected: []string{"opening.hook.lines[0]: has a control or invisible character"},
		},
		{
			name:     "hook line with a break",
			cut:      func(c *Cut) { c.Opening.Hook.Lines[0] = "ХУК\nХУК" },
			expected: []string{"opening.hook.lines[0]: has a control or invisible character"},
		},
		{
			name:     "hook empty line",
			cut:      func(c *Cut) { c.Opening.Hook.Lines[0] = " " },
			expected: []string{"opening.hook.lines[0]: empty"},
		},
		{
			name:     "hook animation",
			cut:      func(c *Cut) { c.Opening.Hook.Animation = "fade" },
			expected: []string{`opening.hook.animation: "fade" is not one of`},
		},
		{
			name:     "hook zoom",
			cut:      func(c *Cut) { c.Opening.Hook.Zoom = 2 },
			expected: []string{"opening.hook.zoom: 2 is out of 1.0–1.6"},
		},
		{
			name:     "no segments",
			cut:      func(c *Cut) { c.Segments, c.Subtitles, c.Titles = nil, nil, nil },
			expected: []string{"segments: no segments"},
		},
		{
			name:     "segment unknown word",
			cut:      func(c *Cut) { c.Segments[1].To = unknownID },
			expected: []string{"segments[1].to: w999 not in transcript"},
		},
		{
			name:     "segment word id malformed",
			cut:      func(c *Cut) { c.Segments[0].From = "w00" },
			expected: []string{"segments[0].from: w00 not in transcript"},
		},
		{
			name:     "segment missing word",
			cut:      func(c *Cut) { c.Segments[0].From = "" },
			expected: []string{"segments[0].from: missing word id"},
		},
		{
			name:     "segment from after to",
			cut:      func(c *Cut) { c.Segments[0].From, c.Segments[0].To = w9, w0 },
			expected: []string{"segments[0]: from w9 is after to w0"},
		},
		{
			name:     "segment zoom",
			cut:      func(c *Cut) { c.Segments[0].Zoom = 0.9 },
			expected: []string{"segments[0].zoom: 0.9 is out of 1.0–1.6"},
		},
		{
			name:     "segments overlap",
			cut:      func(c *Cut) { c.Segments = append(c.Segments, CutSegment{From: w8, To: w11, Zoom: 1}) },
			expected: []string{"segments[2]: overlaps segments[0] (w0..w9)"},
		},
		{
			name: "reel too short",
			cut: func(c *Cut) {
				c.Segments = []CutSegment{{From: w0, To: w5, Zoom: 1}}
				c.Subtitles, c.Titles = c.Subtitles[:1], nil
			},
			expected: []string{"segments: the reel is 3.5 s by its words, want 5–180 s"},
		},
		{
			name:       "reel too long",
			cut:        func(*Cut) {},
			transcript: func(tr *Transcript) { tr.Words[29].End = 200 },
			expected:   []string{"segments: the reel is 193.9 s by its words"},
		},
		{
			name:     "subtitle reveal",
			cut:      func(c *Cut) { c.SubtitleReveal = "lines" },
			expected: []string{`subtitle_reveal: "lines" is not one of`},
		},
		{
			name:     "subtitle three lines",
			cut:      func(c *Cut) { c.Subtitles[0].Text = "раз\nдва\nтри" },
			expected: []string{"subtitles[0].text: 3 lines, want at most 2"},
		},
		{
			name: "subtitle line too long",
			cut: func(c *Cut) {
				c.Subtitles[0].Text = "раз\nочень длинная строка субтитра тут"
			},
			expected: []string{"subtitles[0].text line 2: 33 characters, want at most 32"},
		},
		{
			name:     "subtitle empty",
			cut:      func(c *Cut) { c.Subtitles[1].Text = "" },
			expected: []string{"subtitles[1].text: empty"},
		},
		{
			name:     "subtitle markup",
			cut:      func(c *Cut) { c.Subtitles[1].Text = "<i>раз</i>" },
			expected: []string{"subtitles[1].text: has a forbidden character"},
		},
		{
			name:     "subtitle may be lower case with censored words",
			cut:      func(c *Cut) { c.Subtitles[1].Text = "бл*, ну и ну" },
			expected: nil,
		},
		{
			name:     "subtitle unknown word",
			cut:      func(c *Cut) { c.Subtitles[0].From = unknownID },
			expected: []string{"subtitles[0].from: w999 not in transcript"},
		},
		{
			name: "subtitle word not kept",
			cut: func(c *Cut) {
				c.Subtitles = append(c.Subtitles, Subtitle{Text: "вырезано", From: "w26", To: w31})
			},
			expected: []string{"subtitles[3].to: w31 is not in the main part"},
		},
		{
			name: "subtitle across a joint",
			cut: func(c *Cut) {
				c.Segments = []CutSegment{{From: w0, To: w4, Zoom: 1}, {From: w20, To: w29, Zoom: 1}, {From: w5, To: w9, Zoom: 1}}
				c.Subtitles, c.Titles = []Subtitle{{Text: "через стык", From: w3, To: w6}}, nil
			},
		},
		{
			name:     "subtitle from after to in the reel",
			cut:      func(c *Cut) { c.Subtitles = []Subtitle{{Text: "назад", From: w20, To: w4}} },
			expected: []string{"subtitles[0]: from w20 is after to w4 in the reel"},
		},
		{
			name:     "subtitles overlap",
			cut:      func(c *Cut) { c.Subtitles[1].From = w3 },
			expected: []string{"subtitles[1]: the words w3..w9 overlap a previous subtitle of the main part or are out of the reel order"},
		},
		{
			name:     "subtitles out of the reel order",
			cut:      func(c *Cut) { c.Subtitles[0], c.Subtitles[1] = c.Subtitles[1], c.Subtitles[0] },
			expected: []string{"subtitles[1]: the words w0..w3 overlap a previous subtitle of the main part or are out of the reel order"},
		},
		{
			name:     "subtitle part",
			cut:      func(c *Cut) { c.Subtitles[0].Part = "intro" },
			expected: []string{`subtitles[0].part: "intro" is not one of "teaser", "main"`},
		},
		{
			name:     "teaser subtitle without a teaser",
			cut:      func(c *Cut) { c.Subtitles[0].Part = TeaserSubtitlePart },
			expected: []string{`subtitles[0].part: the reel has no teaser (opening.variant "hook")`},
		},
		{
			name: "teaser subtitle on words of the main part",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w30, To: w33}
				c.Subtitles[0].Part = TeaserSubtitlePart
			},
			expected: []string{"subtitles[0].from: w0 is not in the teaser part", "subtitles[0].to: w3 is not in the teaser part"},
		},
		{
			name: "main subtitle on words of the teaser only",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w30, To: w33}
				c.Subtitles = append([]Subtitle{{Text: teaserText, From: w30, To: w33}}, c.Subtitles...)
			},
			expected: []string{"subtitles[0].from: w30 is not in the main part", "subtitles[0].to: w33 is not in the main part"},
		},
		{
			name: "teaser subtitle after a main one",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w30, To: w33}
				c.Subtitles = append(c.Subtitles, Subtitle{Text: teaserText, From: w30, To: w33, Part: TeaserSubtitlePart})
			},
			expected: []string{"subtitles[3].part: the subtitles of the teaser go before the subtitles of the main part"},
		},
		{
			name: "teaser subtitles overlap within the teaser only",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w2, To: w4}
				c.Subtitles = append([]Subtitle{
					{Text: teaserText, From: w2, To: w3, Part: TeaserSubtitlePart},
					{Text: "тизер снова", From: w3, To: w4, Part: TeaserSubtitlePart},
				}, c.Subtitles...)
			},
			expected: []string{"subtitles[1]: the words w3..w4 overlap a previous subtitle of the teaser part or are out of the reel order"},
		},
		{
			name:     "title lower case",
			cut:      func(c *Cut) { c.Titles[0].Text = "Раздел" },
			expected: []string{"titles[0].text: must be upper case"},
		},
		{
			name:     "title three lines",
			cut:      func(c *Cut) { c.Titles[0].Text = "А\nБ\nВ" },
			expected: []string{"titles[0].text: 3 lines, want at most 2"},
		},
		{
			name:     "title kind",
			cut:      func(c *Cut) { c.Titles[0].Kind = "heading" },
			expected: []string{`titles[0].kind: "heading" is not one of`},
		},
		{
			name:     "title place",
			cut:      func(c *Cut) { c.Titles[0].Place = "middle" },
			expected: []string{`titles[0].place: "middle" is not one of`},
		},
		{
			name:     "title at unknown",
			cut:      func(c *Cut) { c.Titles[0].At = unknownID },
			expected: []string{"titles[0].at: w999 not in transcript"},
		},
		{
			name:     "title until unknown",
			cut:      func(c *Cut) { c.Titles[0].Until = unknownID },
			expected: []string{"titles[0].until: w999 not in transcript"},
		},
		{
			name:     "title at not kept",
			cut:      func(c *Cut) { c.Titles[0].At = w12 },
			expected: []string{"titles[0].at: w12 is not in the main part"},
		},
		{
			name:     "title until not kept",
			cut:      func(c *Cut) { c.Titles[0].Until = w12 },
			expected: []string{"titles[0].until: w12 is not in the main part"},
		},
		{
			name:     "title until before at",
			cut:      func(c *Cut) { c.Titles[0].At, c.Titles[0].Until = w25, "w21" },
			expected: []string{"titles[0].until: w21 is before the word at w25 in the reel"},
		},
		{
			name:     "titles overlap",
			cut:      func(c *Cut) { c.Titles[1].At = "w24" },
			expected: []string{"titles[1]: overlaps titles[0]: one title at a time"},
		},
		{
			name:     "title on the phrase of the hook",
			cut:      func(c *Cut) { c.Titles[0].At, c.Titles[0].Until = w2, w9 },
			expected: []string{"titles[0].at: w2 is not after the phrase of the hook (opening.hook.until w2)"},
		},
		{
			name:     "title before the shortest hook ends",
			cut:      func(c *Cut) { c.Titles[0].At = w3 },
			expected: []string{"titles[0].at: w3 starts 1.8 s into the main part, during the hook (at least 2.0 s)"},
		},
		{
			name: "title 2.4 s into the main part after a short hook phrase",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w30, To: w33}
				c.Titles[0].At = w4
			},
		},
		{
			name: "title on a word of the teaser",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w30, To: w33}
				c.Titles[0].At = w30
			},
			expected: []string{"titles[0].at: w30 is not in the main part"},
		},
		{
			name: "title on a word of both the teaser and the main part is in the main part",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w20, To: w25}
			},
		},
		{
			name:     "titles out of the reel order",
			cut:      func(c *Cut) { c.Titles[0], c.Titles[1] = c.Titles[1], c.Titles[0] },
			expected: []string{"titles[1].at: before the previous title in the reel: titles go in the reel order"},
		},
		{
			name: "titles overlap transitively",
			cut: func(c *Cut) {
				c.Titles = []Title{
					{Text: "А", Kind: ItemTitleKind, At: w20, Until: w29},
					{Text: "Б", Kind: ItemTitleKind, At: "w21", Until: "w22"},
					{Text: "В", Kind: ItemTitleKind, At: w25, Until: "w26"},
				}
			},
			expected: []string{"titles[1]: overlaps titles[0]", "titles[2]: overlaps titles[0]"},
		},
		{
			name: "subtitles overlap transitively",
			cut: func(c *Cut) {
				c.Subtitles = []Subtitle{{Text: "а", From: w0, To: w9}, {Text: "б", From: w2, To: w3}, {Text: "в", From: w5, To: w6}}
			},
			expected: []string{"subtitles[1]: the words w2..w3 overlap", "subtitles[2]: the words w5..w6 overlap"},
		},
		{
			name:     "hook phrase longer than the hook",
			cut:      func(c *Cut) { c.Opening.Hook.Until = w6 },
			expected: []string{"opening.hook.until: w6 ends 4.1 s into the main part: the phrase of the hook must end within 4.0 s"},
		},
		{name: "hook phrase as long as the hook", cut: func(c *Cut) { c.Opening.Hook.Until = w5 }},
		{
			name: "segments overlap transitively",
			cut: func(c *Cut) {
				c.Segments = []CutSegment{{From: w0, To: w30, Zoom: 1}, {From: w5, To: w6, Zoom: 1}, {From: "w10", To: w12, Zoom: 1}}
				c.Subtitles, c.Titles = nil, nil
			},
			expected: []string{"segments[1]: overlaps segments[0] (w0..w30)", "segments[2]: overlaps segments[0] (w0..w30)"},
		},
		{
			name:     "hook until unknown",
			cut:      func(c *Cut) { c.Opening.Hook.Until = unknownID },
			expected: []string{"opening.hook.until: w999 not in transcript"},
		},
		{
			name:     "hook until missing",
			cut:      func(c *Cut) { c.Opening.Hook.Until = "" },
			expected: []string{"opening.hook.until: missing word id"},
		},
		{
			name:     "hook until cut",
			cut:      func(c *Cut) { c.Opening.Hook.Until = w12 },
			expected: []string{"opening.hook.until: w12 is not in the main part"},
		},
		{
			name: "hook until in the teaser",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w30, To: w33}
				c.Opening.Hook.Until = w31
			},
			expected: []string{"opening.hook.until: w31 is not in the main part"},
		},
		{name: "subtitle reveal by default", cut: func(c *Cut) { c.SubtitleReveal = DefaultSubtitleReveal }},
		{
			name: "all errors at once",
			cut: func(c *Cut) {
				c.Version = 0
				c.Segments[1].Zoom = 1.7
				c.SubtitleReveal = "letters"
				c.Titles[1].Kind = ""
			},
			expected: []string{"version:", "segments[1].zoom:", "subtitle_reveal:", "titles[1].kind:"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cut, transcript := validCut(), testTranscript()
			tt.cut(cut)

			if tt.transcript != nil {
				tt.transcript(transcript)
			}

			errs := Validate(cut, transcript)

			got := make([]string, 0, len(errs))
			for _, err := range errs {
				got = append(got, err.Error())
			}

			require.Len(t, got, len(tt.expected), "errors: %q", got)

			for i, expected := range tt.expected {
				assert.Contains(t, got[i], expected)

				var fieldErr *FieldError
				assert.ErrorAs(t, errs[i], &fieldErr)
			}
		})
	}
}

func TestReelLength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cut      func(c *Cut)
		expected float64
	}{
		{name: "segments", cut: func(*Cut) {}, expected: 11.8},
		{
			name: "teaser counts",
			cut: func(c *Cut) {
				c.Opening.Variant, c.Opening.Teaser = TeaserOpeningVariant, &Teaser{From: w30, To: w33}
			},
			expected: 14.1,
		},
		{
			name:     "teaser of the hook variant does not count",
			cut:      func(c *Cut) { c.Opening.Teaser = &Teaser{From: w30, To: w33} },
			expected: 11.8,
		},
		{name: "unknown words are skipped", cut: func(c *Cut) { c.Segments[1].To = unknownID }, expected: 5.9},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cut := validCut()
			tt.cut(cut)

			assert.InDelta(t, tt.expected, ReelLength(cut, testTranscript()), 1e-9)
		})
	}
}

func TestWidthErrors(t *testing.T) {
	t.Parallel()

	// 28 of the widest capitals: wider than 90 % of the frame even at the smallest scale (50 %).
	const wide = "ЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖ"

	tests := []struct {
		name     string
		cut      func(c *Cut)
		expected []string
	}{
		{name: "lines of the usual width", cut: func(*Cut) {}},
		{
			name:     "a line of the hook",
			cut:      func(c *Cut) { c.Opening.Hook.Lines = []string{hookText, wide} },
			expected: []string{"opening.hook.lines[1]: the line is 1380 px wide at the smallest scale 50 %"},
		},
		{
			name: "a line of the topic",
			cut: func(c *Cut) {
				c.Titles = []Title{{Text: topicTitle + "\n" + wide, Kind: TopicTitleKind, At: w4, Until: w9}}
			},
			expected: []string{"titles[0].text: line 2: the line is 1380 px wide"},
		},
		{
			name: "a section title is not the hook's size",
			cut: func(c *Cut) {
				c.Titles = []Title{{Text: wide, Kind: SectionTitleKind, At: w20, Until: w25}}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cut := validCut()
			tt.cut(cut)

			errs := WidthErrors(cut)
			require.Len(t, errs, len(tt.expected))

			for i, want := range tt.expected {
				assert.Contains(t, errs[i].Error(), want)

				var field *FieldError
				require.ErrorAs(t, errs[i], &field)
			}
		})
	}
}

func TestWarnings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		teaser   *Teaser
		expected []string
	}{
		{name: "no teaser"},
		{name: "a teaser of 2.3 s", teaser: &Teaser{From: w30, To: w33}},
		{
			name: "a teaser of 4.1 s", teaser: &Teaser{From: w25, To: w31},
			expected: []string{"opening.teaser: the teaser is 4.1 s by its words, the style wants at most 3.5 s"},
		},
		{name: "unknown words: Validate reports them", teaser: &Teaser{From: w25, To: unknownID}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cut := validCut()
			if tt.teaser != nil {
				cut.Opening.Variant, cut.Opening.Teaser = TeaserOpeningVariant, tt.teaser
			}

			got := Warnings(cut, testTranscript())
			require.Len(t, got, len(tt.expected))

			for i, want := range tt.expected {
				assert.Contains(t, got[i], want)
			}
		})
	}
}
