package reel

// CutVersion is the version of cut.json this package reads.
const CutVersion = 1

// UntilEnd is Title.Until of a title shown to the end of the reel.
const UntilEnd = "end"

// Cut is cut.json: the decision of the editor agent about a reel. Words are referred to by their ids in
// transcript.json; Go executes the decision and never changes its content.
type Cut struct {
	Version        int            `json:"version"`
	Opening        Opening        `json:"opening"`
	Segments       []CutSegment   `json:"segments"`
	Subtitles      []Subtitle     `json:"subtitles"`
	SubtitleReveal SubtitleReveal `json:"subtitle_reveal"`
	Titles         []Title        `json:"titles"`
	Notes          string         `json:"notes,omitempty"`
}

// OpeningVariant is how the reel starts.
type OpeningVariant string

const (
	// TeaserOpeningVariant: a piece of the source (Opening.Teaser) first, then the main part with the hook.
	TeaserOpeningVariant OpeningVariant = "teaser"
	// HookOpeningVariant: the main part from its start, with the hook over it.
	HookOpeningVariant OpeningVariant = "hook"
)

// Opening is the start of the reel.
type Opening struct {
	Variant OpeningVariant `json:"variant"`
	// Teaser is required with TeaserOpeningVariant and not allowed with HookOpeningVariant.
	Teaser *Teaser `json:"teaser,omitempty"`
	// Hook is required with both variants.
	Hook *Hook `json:"hook,omitempty"`
}

// Span is the words from From to To (ids), both included.
type Span struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Teaser is the piece of the source the reel starts with: the words From..To (ids), both included, in black and white
// with the interface of a camera over it, at Zoom (MinZoom..MaxZoom as a segment; 0 — DefaultTeaserZoom, W2.3). The
// interface of the camera is drawn over the picture and is not zoomed.
type Teaser struct {
	From string  `json:"from"`
	To   string  `json:"to"`
	Zoom float64 `json:"zoom,omitempty"`
}

// DefaultTeaserZoom is the zoom of a teaser without one: the whole frame.
const DefaultTeaserZoom = 1.0

// Span is the words of the teaser.
func (t Teaser) Span() Span {
	return Span{From: t.From, To: t.To}
}

// ZoomOrDefault is the zoom of the teaser, DefaultTeaserZoom when it has none.
func (t Teaser) ZoomOrDefault() float64 {
	if t.Zoom == 0 {
		return DefaultTeaserZoom
	}

	return t.Zoom
}

// HookAnimation is how the hook appears.
type HookAnimation string

const (
	SelectBoxHookAnimation  HookAnimation = "select_box"
	TypewriterHookAnimation HookAnimation = "typewriter"
	NoneHookAnimation       HookAnimation = "none"
)

// Hook is the title over the start of the main part: to the end of the word Until (of the main part, where the phrase
// of the hook ends), HookDuration of it from the start of the main part. No Lines (W2.2): the hook is the speech with
// its subtitles alone — no coloured text, Animation none and no SpeedLines; Until and Zoom still make its time and its
// close-up.
type Hook struct {
	Lines      []string      `json:"lines"`
	Until      string        `json:"until"`
	Animation  HookAnimation `json:"animation"`
	SpeedLines bool          `json:"speed_lines"`
	// Zoom is the scale of the picture while the hook is shown (MinZoom..MaxZoom).
	Zoom float64 `json:"zoom"`
}

// CutSegment is a piece of the main part: the words From..To of the source, in the order of the reel.
type CutSegment struct {
	From string  `json:"from"`
	To   string  `json:"to"`
	Zoom float64 `json:"zoom"`
}

// Span is the words of the segment.
func (s CutSegment) Span() Span {
	return Span{From: s.From, To: s.To}
}

// Subtitle is a subtitle: Text shows the speech of the words From..To of its Part ("\n" breaks the line). From..To
// is a continuous piece of the words of the part in the order of the reel: across the joints of the segments too.
type Subtitle struct {
	Text string       `json:"text"`
	From string       `json:"from"`
	To   string       `json:"to"`
	Part SubtitlePart `json:"part,omitempty"`
}

// SubtitlePart is the part of the reel a subtitle is in.
type SubtitlePart string

const (
	// DefaultSubtitlePart (empty) is MainSubtitlePart.
	DefaultSubtitlePart SubtitlePart = ""
	// TeaserSubtitlePart: the words are in opening.teaser; these subtitles go first.
	TeaserSubtitlePart SubtitlePart = "teaser"
	// MainSubtitlePart: the words are in the segments.
	MainSubtitlePart SubtitlePart = "main"
)

// SubtitleReveal is how a subtitle line appears.
type SubtitleReveal string

const (
	// DefaultSubtitleReveal (empty) is PhraseSubtitleReveal (W2.2; it was WordsSubtitleReveal).
	DefaultSubtitleReveal SubtitleReveal = ""
	// WordsSubtitleReveal: the words of a line appear as they are said.
	WordsSubtitleReveal SubtitleReveal = "words"
	// PhraseSubtitleReveal: the line appears whole.
	PhraseSubtitleReveal SubtitleReveal = "phrase"
)

// ByWords: the words of a line appear as they are said (only WordsSubtitleReveal; empty is the phrase).
func (r SubtitleReveal) ByWords() bool {
	return r == WordsSubtitleReveal
}

// TitleKind is the kind of a title.
type TitleKind string

const (
	SectionTitleKind TitleKind = "section"
	ItemTitleKind    TitleKind = "item"
	CTATitleKind     TitleKind = "cta"
	// TopicTitleKind is the topic of the reel after the hook (W2.2): at most one, the first of the titles, up to
	// MaxTopicLines lines, drawn as large as the hook.
	TopicTitleKind TitleKind = "topic"
)

// TitlePlace is where a title stands relative to the subtitle line.
type TitlePlace string

const (
	// DefaultTitlePlace (empty) is AboveTitlePlace.
	DefaultTitlePlace TitlePlace = ""
	AboveTitlePlace   TitlePlace = "above"
	BelowTitlePlace   TitlePlace = "below"
)

// Title is a title shown from the start of the word At to the end of the word Until (or UntilEnd).
type Title struct {
	Text  string     `json:"text"`
	Kind  TitleKind  `json:"kind"`
	At    string     `json:"at"`
	Until string     `json:"until"`
	Place TitlePlace `json:"place,omitempty"`
}
