package subtitles

import (
	"math"
	"strconv"
	"strings"
)

const (
	handleStyleName = "Handle"
	cardStyleName   = "Card"
	// handleLayer draws the handle above the notes; the card darkens everything under it.
	handleLayer = 3
	// topRightAlignment and centerAlignment are ASS \an9 and \an5.
	topRightAlignment = 9
	centerAlignment   = 5
	// bezierCircle: the control points of a quarter circle drawn by a cubic curve, in radii.
	bezierCircle = 0.5523
	// Places of the handle with handle.y 0 (auto): on the row of the words in the word layout; in the phrase layout
	// under the subtitles shifted under the hook (above the buttons, clear of titles at the top for subtitles at the
	// bottom), or between the hook and the subtitles in the middle.
	wordHandleY   = 620
	phraseHandleY = 840
	middleHandleY = 700
)

// HandleStyle is the look and the place of the handle over the reel: small translucent text with the icon before it,
// right-aligned Right px from the right edge, its top at Y; a handle wider than MaxWidth (the icon included) is
// squeezed.
type HandleStyle struct {
	TextStyle

	Right int
	// Y is the top of the handle; 0: auto (the row of the words, or below the phrase subtitles).
	Y int
	// Shadow of the handle, its icon and the card's text: it keeps the white readable on a light background.
	Shadow Border
}

// EndCardStyle is the card over the last Duration seconds of the reel: the frame darkens (Shade is the opacity of the
// black, fading in over Fade ms) and the icon and the handle stand large in the middle.
type EndCardStyle struct {
	TextStyle
}

func defaultHandle() HandleStyle {
	return HandleStyle{
		TextStyle: TextStyle{Font: defaultFont, Size: 32, Color: white},
		Right:     40,
		Shadow:    Border{Color: strongShadow, Size: 2.5},
	}
}

func defaultEndCard() EndCardStyle {
	return EndCardStyle{
		TextStyle: TextStyle{Font: defaultFont, Size: 64, Color: white},
	}
}

// handleY is the top of the handle: as set, or auto (handle.y 0) by the layout.
func (s *Style) handleY() int {
	switch {
	case s.Handle.Y != 0:
		return s.Handle.Y
	case s.wordMode():
		return wordHandleY
	case s.Layout.Position == MiddlePosition:
		return middleHandleY
	default:
		return phraseHandleY
	}
}

// scaleTag is \fscx of the scale, "" for the full width.
func scaleTag(scale int) string {
	if scale == fullScaleX {
		return ""
	}

	return `\fscx` + strconv.Itoa(scale)
}

// point is a point of a drawing.
type point struct {
	x, y float64
}

// segment of a contour: a line to the point to, or a cubic curve through the control points c1 and c2.
type segment struct {
	c1, c2, to point
	curve      bool
}

// closedPath is a closed contour: from start through the segments back to start.
type closedPath struct {
	start    point
	segments []segment
}

// contour writes the path as ASS drawing commands, clockwise as it is or, reverse, the other way (an inner contour
// drawn the other way cuts a hole in the fill).
func contour(path closedPath, reverse bool) string {
	if reverse {
		path = reversed(path)
	}

	var b strings.Builder

	b.WriteString("m " + points(path.start))

	for _, s := range path.segments {
		if s.curve {
			b.WriteString(" b " + points(s.c1, s.c2, s.to))
		} else {
			b.WriteString(" l " + points(s.to))
		}
	}

	return b.String()
}

// reversed is the same contour drawn the other way.
func reversed(path closedPath) closedPath {
	out := make([]segment, 0, len(path.segments))

	for i := len(path.segments) - 1; i >= 0; i-- {
		from := path.start
		if i > 0 {
			from = path.segments[i-1].to
		}

		s := path.segments[i]
		out = append(out, segment{c1: s.c2, c2: s.c1, to: from, curve: s.curve})
	}

	return closedPath{start: path.start, segments: out}
}

// circlePath is a circle of the radius around the center, clockwise.
func circlePath(center point, radius float64) closedPath {
	k := radius * bezierCircle
	x, y := center.x, center.y

	return closedPath{start: point{x, y - radius}, segments: []segment{
		{c1: point{x + k, y - radius}, c2: point{x + radius, y - k}, to: point{x + radius, y}, curve: true},
		{c1: point{x + radius, y + k}, c2: point{x + k, y + radius}, to: point{x, y + radius}, curve: true},
		{c1: point{x - k, y + radius}, c2: point{x - radius, y + k}, to: point{x - radius, y}, curve: true},
		{c1: point{x - radius, y - k}, c2: point{x - k, y - radius}, to: point{x, y - radius}, curve: true},
	}}
}

// tenthsPerUnit rounds the drawing coordinates to tenths of a pixel.
const tenthsPerUnit = 10

// points writes the coordinates of the points rounded to tenths of a pixel.
func points(ps ...point) string {
	out := make([]string, 0, 2*len(ps))
	for _, p := range ps {
		out = append(out, tenth(p.x), tenth(p.y))
	}

	return strings.Join(out, " ")
}

func tenth(v float64) string {
	return formatFloat(math.Round(v*tenthsPerUnit) / tenthsPerUnit)
}

// brandStyleLines are the styles of the handle (top right, Right px from the edge, its top at Y) and of the card
// (centered), with the shadow of the handle.
func brandStyleLines(style *Style) string {
	h, c := &style.Handle, &style.EndCard
	handle := styleSpec{
		name: handleStyleName, text: &h.TextStyle, outline: style.Outline.Color, back: h.Shadow.Color,
		borderStyle: outlineBorderStyle, shadow: h.Shadow.Size,
		alignment: topRightAlignment, marginR: h.Right, marginV: style.handleY(),
	}
	card := styleSpec{
		name: cardStyleName, text: &c.TextStyle, outline: style.Outline.Color, back: h.Shadow.Color,
		borderStyle: outlineBorderStyle, shadow: h.Shadow.Size, alignment: centerAlignment,
	}

	return handle.line() + "\n" + card.line() + "\n"
}

// styleSpec is a style line of the document.
type styleSpec struct {
	name                      string
	text                      *TextStyle
	outline, back             string
	borderStyle               int
	outlineSize, shadow       float64
	alignment                 int
	marginL, marginR, marginV int
}

func (sp *styleSpec) line() string {
	bold := 0
	if sp.text.Bold {
		bold = assBold
	}

	fields := []string{
		sp.name, sp.text.Font, strconv.Itoa(sp.text.Size),
		assColor(sp.text.Color), assColor(sp.text.Color), assColor(sp.outline), assColor(sp.back),
		strconv.Itoa(bold), "0", "0", "0", "100", "100", "0", "0", strconv.Itoa(sp.borderStyle),
		formatFloat(sp.outlineSize), formatFloat(sp.shadow),
		strconv.Itoa(sp.alignment), strconv.Itoa(sp.marginL), strconv.Itoa(sp.marginR), strconv.Itoa(sp.marginV), "1",
	}

	return "Style: " + strings.Join(fields, ",")
}
