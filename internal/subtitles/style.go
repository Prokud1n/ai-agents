package subtitles

import (
	"fmt"
	"strconv"
	"strings"
)

// Reels frame and the Instagram interface over it, in pixels of the 1080×1920 frame. Text placed inside these
// zones is covered: the top bar ("Reels", camera), the caption, audio line and author at the bottom,
// and the like/comment/share buttons on the right.
const (
	FrameWidth  = 1080
	FrameHeight = 1920

	SafeZoneTop    = 250
	SafeZoneBottom = 420
	SafeZoneRight  = 140
	SafeZoneLeft   = 60
)

// Position is where the subtitles stand in the frame.
type Position string

const (
	TopPosition    Position = "top"
	MiddlePosition Position = "middle"
	BottomPosition Position = "bottom"
)

// LayoutMode is how the speech is shown.
type LayoutMode string

const (
	// WordMode shows one word at a time (a number with its unit together) on a small plate at a fixed place, as the
	// reels the trainer chose as references do.
	WordMode LayoutMode = "word"
	// PhraseMode shows phrases of a few words in lines, with key words accented and a vignette behind them.
	PhraseMode LayoutMode = "phrase"
)

const (
	// lineHeightFactor estimates a line's height from the font size (ascent, descent and gap).
	lineHeightFactor = 1.25

	rgbHexLen  = 6
	rgbaHexLen = 8
	hexBase    = 16
	byteBits   = 8
	opaque     = 0xFF
)

// Style is the look of the texts over the reel: the brand book of the trainer goes here (DefaultStyle, ExplicitStyle).
type Style struct {
	Text    TextStyle
	Accent  AccentStyle
	Outline Border
	Shadow  Border
	// Vignette darkens the frame softly behind the subtitles, for readability without an outline.
	Vignette Vignette
	Layout   Layout
	// Title is the look of the exercise titles of a workout («Выпады — 12 раз»), apart from the speech subtitles.
	Title TitleStyle
	// Hook is the look of the hook title over the first seconds of the reel; the screen notes of a talking head (a
	// list, its items, short callouts) are drawn in it too, at its place after it.
	Hook HookStyle
	// WordBox is the look and the place of a word in the word layout (layout.mode word).
	WordBox WordBoxStyle
	// Handle is the trainer's Instagram handle over the whole reel; EndCard the card with it over the last seconds.
	Handle  HandleStyle
	EndCard EndCardStyle
	// Section is the look of the section headings of a talking head («СТРАХ 1»): one at a time above the subtitles.
	Section SectionStyle
	// Topbar is the small line at the top over the whole reel («tg: @ana_prokudina» on the left, «2x» on the right).
	Topbar TopbarStyle
}

// TitleStyle is the look and the place of the exercise titles. They stand at the edge opposite the subtitles, clear
// of them and of the Instagram interface; a title is at most titleLines lines (libass wraps it within the side
// margins of the subtitles).
type TitleStyle struct {
	TextStyle

	// Position empty: the edge opposite the subtitles (bottom for subtitles at the top or in the middle).
	Position Position
	// Margin from the frame edge of the position (top or bottom; unused in the middle).
	Margin int
	// Box is the color of the box under the title, "#RRGGBBAA"; empty: no box, the outline and shadow of the
	// subtitles. BoxPadding is the box around the text, in pixels.
	Box        string
	BoxPadding float64
}

// Vignette darkens the frame from the edge where the subtitles stand (top or bottom; none for middle): evenly
// with Opacity from the edge to the bottom of the subtitle block (margin + block height), then fading out over
// Fade pixels.
type Vignette struct {
	Enabled bool
	Opacity float64
	Fade    int
}

// TextStyle is a font with its look. Font is the family name as the font declares it (fc-scan shows it);
// its file must be in SUBTITLES_FONTS_DIR.
type TextStyle struct {
	Font  string
	Size  int
	Bold  bool
	Color string // #RRGGBB or #RRGGBBAA (AA is opacity)
}

// AccentStyle is the look of key words and how they are chosen.
type AccentStyle struct {
	TextStyle
}

// Border is an outline (Size is its width) or a shadow (Size is its offset), in pixels.
type Border struct {
	Color string
	Size  float64
}

// Layout places the subtitles and limits their length. The word layout (Mode word) has a place of its own (WordBox):
// the rest of Layout, the accents and the vignette are for the phrase layout.
type Layout struct {
	Mode     LayoutMode
	Position Position
	// Distance from the frame edge to the text for top and bottom positions; at least the safe zone.
	MarginTop    int
	MarginBottom int
	// MarginSide is the same on the left and right, so the text stays centered and clear of the buttons.
	MarginSide int
	MaxLines   int
	// MaxLineChars limits a line; 0 means as many as fit: the width between margins divided by the font size
	// and CharWidth, the average width of a character in font sizes (about 0.5 for Manrope). A larger value
	// than fits is an error. A subtitle has at most MaxLines lines plus a line for its accent.
	MaxLineChars int
	CharWidth    float64
	// FadeIn is the fade-in of a phrase subtitle after a gap (not between subtitles that follow each other), ms; 0:
	// none.
	FadeIn int
}

// The accent font and color of the default style: the key words, the exercise titles and the hook's key word.
const (
	defaultAccentFont  = "Fira Sans Extra Condensed ExtraBold"
	defaultAccentColor = "#F2B94B"
	// defaultFont is the font of the speech, the word plate, the handle and the card; white is their light color.
	defaultFont = "Manrope Medium"
	// regularFont is Manrope Regular (Manrope-Regular.ttf): the hook of the phrase layout and the trainer's speech.
	regularFont = "Manrope"
	white       = "#FFFFFF"
	// softShadow is the shadow of the phrase layout (40 % black); strongShadow keeps white text without a vignette
	// readable on a light background (75 % black).
	softShadow   = "#00000066"
	strongShadow = "#000000BF"
	// peach is the color of the trainer's hook and section headings.
	peach = "#E8A080"
	// topbarGray is the translucent light gray of the top line (55 % white).
	topbarGray = "#FFFFFF8C"
)

// DefaultStyle is the trainer's own look, measured on the reel she edited and published herself (T3.20): the speech in
// phrases of one or two lines, small white Manrope Regular in small letters, centered at the top under the top line,
// without accents, plates or a vignette (a light shadow only); the hook in large peach Fira Sans Extra Condensed
// ExtraBold capitals that appears as an object selected in an editor (a thin frame with handles and a cursor growing
// to its size) and stays until the first section; the section headings («СТРАХ 1») in the same peach capitals above
// the subtitles, one at a time; the top line «tg: @ana_prokudina … 2x» in small translucent gray. It starts from
// PhraseStyle, the look of before. reel render draws ExplicitStyle, made from it.
//
// Sizes are ASS font sizes, the height of a line (for Manrope it is 1.37 of the em, for Fira 1.2): 60 is the 44 px
// letters of her subtitles, 122 the 102 px ones of her hook. A subtitle fades in after a pause; the hook takes two
// lines made smaller rather than three (hook.fit_scale).
func DefaultStyle() Style {
	style := PhraseStyle()
	style.Text = TextStyle{Font: regularFont, Size: 60, Color: white}
	style.Shadow = Border{Color: softShadow, Size: 2}
	style.Vignette.Enabled = false
	style.Layout = Layout{
		Mode:         PhraseMode,
		Position:     TopPosition,
		MarginTop:    455,
		MarginBottom: 440,
		MarginSide:   SafeZoneRight,
		MaxLines:     2,
		MaxLineChars: 30,
		CharWidth:    0.41,
		FadeIn:       200,
	}
	style.Hook = HookStyle{
		TextStyle:  TextStyle{Font: defaultAccentFont, Size: 122, Color: peach},
		Fade:       150,
		Gap:        24,
		CharWidth:  0.41,
		BoxPadding: 12,
		Shadow:     Border{Color: softShadow, Size: 2},
		Margin:     410,
		MarginSide: 60,
		FitScale:   trainerHookFitScale,
	}
	style.Section = SectionStyle{
		TextStyle: TextStyle{Font: defaultAccentFont, Size: 78, Color: peach},
		Margin:    372,
		Fade:      150,
	}
	style.Topbar = defaultTopbar()
	style.Topbar.Enabled = true

	return style
}

// PhraseStyle is the look chosen by the customer before the references: small ivory Manrope Medium at the top of the
// frame below the Instagram bar, key words in warm yellow Fira Sans Extra Condensed ExtraBold capitals, no outline or
// box — a dark vignette at the top (even under the subtitles, then fading) and a light shadow keep the text readable.
//
// Sizes: the 1080 px frame is about 390 pt wide on a phone, so 56 px is about 20 pt — larger than iOS body text
// (17 pt), a third smaller than typical Reels captions; condensed capitals need 64 px to look as large.
func PhraseStyle() Style {
	return Style{
		Text: TextStyle{Font: defaultFont, Size: 56, Color: "#F5F0E1"},
		Accent: AccentStyle{
			TextStyle: TextStyle{Font: defaultAccentFont, Size: 64, Color: defaultAccentColor},
		},
		Outline:  Border{Color: "#000000", Size: 0},
		Shadow:   Border{Color: softShadow, Size: 2},
		Vignette: Vignette{Enabled: true, Opacity: 0.6, Fade: 320},
		Layout: Layout{
			Mode:         PhraseMode,
			Position:     TopPosition,
			MarginTop:    260,
			MarginBottom: 440,
			MarginSide:   SafeZoneRight,
			MaxLines:     2,
			MaxLineChars: 22,
			CharWidth:    0.5,
		},
		Title: TitleStyle{
			TextStyle:  TextStyle{Font: defaultAccentFont, Size: 72, Color: defaultAccentColor},
			Margin:     460,
			Box:        "#000000B3",
			BoxPadding: 14,
		},
		Hook: HookStyle{
			TextStyle:  TextStyle{Font: regularFont, Size: 60, Color: white},
			Fade:       150,
			Gap:        20,
			CharWidth:  0.5,
			BoxPadding: 12,
			Shadow:     Border{Color: softShadow, Size: 2},
		},
		WordBox: defaultWordBox(),
		Handle:  defaultHandle(),
		EndCard: defaultEndCard(),
		Section: defaultSection(),
		Topbar:  defaultTopbar(),
	}
}

// blockHeight estimates the height of the tallest subtitle: MaxLines lines and an accent line.
func (s *Style) blockHeight() int {
	return int(float64((s.Layout.MaxLines+1)*max(s.Text.Size, s.Accent.Size)) * lineHeightFactor)
}

// vignetteSpan returns the even part of the vignette — from the frame edge to the far side of the subtitle
// block — and whether it starts at the bottom edge. In the middle position there is no vignette (0).
func (s *Style) vignetteSpan() (plateau int, bottom bool) {
	switch s.Layout.Position {
	case TopPosition:
		return s.Layout.MarginTop + s.blockHeight(), false
	case BottomPosition:
		return s.Layout.MarginBottom + s.blockHeight(), true
	default:
		return 0, false
	}
}

// lineChars is the line length limit: set in the style or as many as fit between the margins.
func (s *Style) lineChars() int {
	if s.Layout.MaxLineChars > 0 {
		return s.Layout.MaxLineChars
	}

	return s.fittingChars()
}

// fittingChars estimates how many characters fit between the margins.
func (s *Style) fittingChars() int {
	width := float64(FrameWidth - 2*s.Layout.MarginSide)

	return max(int(width/(float64(s.Text.Size)*s.Layout.CharWidth)), 1)
}

// opacity returns the AA part of #RRGGBBAA, or opaque for #RRGGBB. The color is validated beforehand.
func opacity(color string) uint64 {
	hex := strings.TrimPrefix(color, "#")
	if len(hex) != rgbaHexLen {
		return opaque
	}

	alpha, _ := strconv.ParseUint(hex[rgbHexLen:], hexBase, byteBits)

	return alpha
}

// assColor converts #RRGGBB[AA] (AA is opacity) to the ASS &HAABBGGRR form (AA is transparency).
// The color is validated beforehand.
func assColor(color string) string {
	hex := strings.TrimPrefix(color, "#")

	return fmt.Sprintf("&H%02X%s%s%s", opaque-opacity(color), strings.ToUpper(hex[4:6]), strings.ToUpper(hex[2:4]), strings.ToUpper(hex[0:2]))
}

// titlePosition is where the titles stand: as set, or at the edge opposite the subtitles (at the bottom in the word
// layout: the words stand at the top).
func (s *Style) titlePosition() Position {
	switch {
	case s.Title.Position != "":
		return s.Title.Position
	case s.Layout.Position == BottomPosition && !s.wordMode():
		return TopPosition
	default:
		return BottomPosition
	}
}

// wordMode: the speech is shown one word at a time (layout.mode word).
func (s *Style) wordMode() bool {
	return s.Layout.Mode == WordMode
}
