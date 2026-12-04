package subtitles

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	topbarStyleName = "Topbar"
	// middleLeftAlignment and middleRightAlignment are ASS \an4 and \an6: the top line stands by its middle.
	middleLeftAlignment  = 4
	middleRightAlignment = 6
	// maxTopbarRunes is the longest text of the top line.
	maxTopbarRunes = 40
)

// ErrInvalidTopbar: a text of the top line that is longer than maxTopbarRunes or has a character that is not printable
// or is markup ({ } \ < >).
var ErrInvalidTopbar = errors.New("invalid top line text")

// CheckTopbar checks a text of the top line (REELS_TOPBAR_LEFT, REELS_TOPBAR_RIGHT): empty (nothing drawn), or at most
// 40 printable characters without { } \ < > (no line breaks, invisible characters or ASS markup reach the document).
func CheckTopbar(text string) error {
	if text == "" {
		return nil
	}

	bad := strings.ContainsFunc(text, func(r rune) bool {
		return !unicode.IsPrint(r) || strings.ContainsRune(`{}\<>`, r)
	})

	if bad || utf8.RuneCountInString(text) > maxTopbarRunes {
		return fmt.Errorf("top line text %q must be 1-%d printable characters without { } \\ < >: %w", text,
			maxTopbarRunes, ErrInvalidTopbar)
	}

	return nil
}

// TopbarStyle is the look and the place of the top line over the whole reel, as the interface of a camera: a text at
// the left edge (REELS_TOPBAR_LEFT, «tg: @ana_prokudina») and one at the right edge (REELS_TOPBAR_RIGHT, «2x»), small
// translucent gray, their middle at Y, Side px from the edges; a text wider than MaxWidth is squeezed.
type TopbarStyle struct {
	TextStyle

	Enabled bool
	// RightSize is the size of the right text («2x» is larger in her reels); 0: size.
	RightSize int
	// Y is the middle of the line, px from the top of the frame.
	Y        int
	Side     int
	MaxWidth int
	// CharWidth is the average width of a character in font sizes, for the estimate of a text's width.
	CharWidth float64
	Shadow    Border
}

// defaultTopbar is the top line of the trainer's reel: Manrope Regular, the left text 32 px letters and «2x» 42 px,
// 55 % white, the middle at 286 px, 60 px from the edges. Off outside the trainer's style.
func defaultTopbar() TopbarStyle {
	return TopbarStyle{
		TextStyle: TextStyle{Font: regularFont, Size: 44, Color: topbarGray},
		RightSize: 58,
		Y:         286,
		Side:      SafeZoneLeft,
		MaxWidth:  440,
		CharWidth: 0.42,
		Shadow:    Border{Color: softShadow, Size: 0},
	}
}

// rightSize is the size of the right text.
func (t *TopbarStyle) rightSize() int {
	if t.RightSize > 0 {
		return t.RightSize
	}

	return t.Size
}

// topbarSpan is the band of the top line: the larger of its sizes with the line spacing, around Y.
func (s *Style) topbarSpan() (top, bottom int) {
	t := &s.Topbar
	height := int(float64(max(t.Size, t.rightSize())) * lineHeightFactor)

	return t.Y - height/2, t.Y + height - height/2
}

// topbarEvents are the texts of the top line from the start of the reel to end, fading out over fadeOut ms: each
// that is set and passes CheckTopbar, when the style has the line. A text wider than topbar.max_width is
// squeezed; the text is escaped like speech.
func topbarEvents(branding *Branding, end float64, fadeOut int, style *Style) string {
	t := &style.Topbar
	if !t.Enabled {
		return ""
	}

	sides := []struct {
		text            string
		alignment, x    int
		size            int
		sizeTagRequired bool
	}{
		{text: branding.TopbarLeft, alignment: middleLeftAlignment, x: t.Side, size: t.Size},
		{
			text: branding.TopbarRight, alignment: middleRightAlignment, x: FrameWidth - t.Side, size: t.rightSize(),
			sizeTagRequired: t.rightSize() != t.Size,
		},
	}

	var b strings.Builder

	for _, side := range sides {
		if side.text == "" || CheckTopbar(side.text) != nil {
			continue
		}

		fit := max(int(float64(t.MaxWidth)/(float64(side.size)*t.CharWidth)), 1)
		tags := fmt.Sprintf(`\an%d\pos(%d,%d)\q2`, side.alignment, side.x, t.Y)

		if side.sizeTagRequired {
			tags += `\fs` + strconv.Itoa(side.size)
		}

		tags += fadTag(0, fadeOut) + scaleTag(charsScale(utf8.RuneCountInString(side.text), fit))

		fmt.Fprintf(&b, "Dialogue: %d,%s,%s,%s,,0,0,0,,{%s}%s\n", handleLayer, formatTime(0), formatTime(end),
			topbarStyleName, tags, escapeText(side.text))
	}

	return b.String()
}

// topbarStyleLine is the style of the top line: no outline, its own shadow.
func topbarStyleLine(style *Style) string {
	t := &style.Topbar
	spec := styleSpec{
		name: topbarStyleName, text: &t.TextStyle, outline: style.Outline.Color, back: t.Shadow.Color,
		borderStyle: outlineBorderStyle, shadow: t.Shadow.Size, alignment: middleLeftAlignment,
	}

	return spec.line()
}
