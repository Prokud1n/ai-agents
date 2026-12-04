package subtitles

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// The drawings over the picture of reel render (W1.5): the speed lines over the start of the hook and the interface of
// a camera over the teaser. Their texts are constants: nothing of cut.json is drawn here.

// The speed lines (opening.hook.speed_lines): thin white wedges from the edges of the frame towards the hook, as in a
// comic, over its first speedLinesDuration; the set changes every speedLinesStep (2–3 frames), they fade out over the
// last speedLinesFade. Around the middle of the hook nothing is drawn: a circle of speedLinesClear of the smaller side
// of the frame and the hook's frame with speedLinesClearPad around it; nor over the face (W2.2: on the live reel the
// wedges reached the cheeks in the first 0.5 s) — the middle of the frame, faceLeft..faceRight of its width and
// faceTop..faceBottom of its height (a close-up), with the pad around it.
const (
	speedLinesDuration = 1.0  // s
	speedLinesStep     = 0.08 // s
	speedLinesFade     = 0.3  // s
	speedLinesCount    = 20
	speedLinesClear    = 0.4
	speedLinesClearPad = 24.0 // px
	// speedLinesWidth: a wedge is this wide at the edge, px, from the first to the second.
	speedLinesWidthMin = 6.0
	speedLinesWidthMax = 20.0
	// speedLinesAngleJitter moves a wedge from its even place by up to this share of the angle between two.
	speedLinesAngleJitter = 0.35
	// speedLinesInnerJitter: the inner end of a wedge stands up to this share of its room farther from the middle.
	speedLinesInnerJitter = 0.35
	// The face of a talking head in the frame (the close-up of the hook: about 30–60 % of the height), shares.
	faceLeft   = 0.22
	faceRight  = 0.78
	faceTop    = 0.3
	faceBottom = 0.6
	// directionEpsilon: a direction this close to an axis runs along it.
	directionEpsilon = 1e-9
	// speedLinesMinLength: a wedge shorter than this (the edge is near the clear room) is not drawn, px.
	speedLinesMinLength = 40.0
	// speedLinesLayer: over the video and the subtitles, under the hook (hookLayer).
	speedLinesLayer = 1
	// speedLinesAlpha: the wedges are this transparent (almost opaque white).
	speedLinesAlpha = 0x10
	// The pseudo-random numbers of the sets: the fractional part of a large sine (the same on every run).
	noiseSet   = 12.9898
	noiseIndex = 78.233
	noiseKind  = 37.719
	noiseScale = 43758.5453
)

// speedLines is the geometry of the speed lines: the middle they point to, the radius of the clear circle, the half
// size of the clear box (the hook's frame with the pad) and the clear box of the face (with the pad).
type speedLines struct {
	center point
	radius float64
	half   point
	face   [2]point
}

// speedLinesFor are the speed lines around the hook of the selection (its middle and its frame at its scale).
func speedLinesFor(sel *selection) speedLines {
	return speedLines{
		center: sel.center, radius: speedLinesClear * min(FrameWidth, FrameHeight),
		half: point{x: sel.frame.x/2 + speedLinesClearPad, y: sel.frame.y/2 + speedLinesClearPad},
		face: [2]point{
			{x: faceLeft*FrameWidth - speedLinesClearPad, y: faceTop*FrameHeight - speedLinesClearPad},
			{x: faceRight*FrameWidth + speedLinesClearPad, y: faceBottom*FrameHeight + speedLinesClearPad},
		},
	}
}

// clearDistance is how far from the middle the clear room ends in the direction of the angle: the farthest of the
// circle, the box and the face's box the direction passes through.
func (s speedLines) clearDistance(angle float64) float64 {
	box := math.Inf(1)
	if c := math.Abs(math.Cos(angle)); c > 0 {
		box = s.half.x / c
	}

	if sn := math.Abs(math.Sin(angle)); sn > 0 {
		box = min(box, s.half.y/sn)
	}

	return max(s.radius, box, s.faceExit(angle))
}

// faceExit is how far from the middle the direction of the angle leaves the face's box (the slabs of its sides); 0
// when it does not pass through it.
func (s speedLines) faceExit(angle float64) float64 {
	enter, exit := 0.0, math.Inf(1)

	for _, axis := range []struct{ from, d, lo, hi float64 }{
		{from: s.center.x, d: math.Cos(angle), lo: s.face[0].x, hi: s.face[1].x},
		{from: s.center.y, d: math.Sin(angle), lo: s.face[0].y, hi: s.face[1].y},
	} {
		if math.Abs(axis.d) < directionEpsilon {
			if axis.from < axis.lo || axis.from > axis.hi {
				return 0
			}

			continue
		}

		a, b := (axis.lo-axis.from)/axis.d, (axis.hi-axis.from)/axis.d
		enter, exit = max(enter, min(a, b)), min(exit, max(a, b))
	}

	if exit < enter || exit <= 0 {
		return 0
	}

	return exit
}

// noise is a pseudo-random number in [0, 1) of a set, a wedge and what it decides.
func noise(set, index, kind int) float64 {
	v := math.Abs(math.Sin(float64(set)*noiseSet+float64(index)*noiseIndex+float64(kind)*noiseKind) * noiseScale)

	return v - math.Floor(v)
}

// The kinds of noise of a wedge.
const (
	angleNoise = iota
	innerNoise
	widthNoise
)

// wedges are the triangles of the set: the inner end (towards the middle, outside the clear room) and two points
// on the edge of the frame. A wedge whose edge is too near the clear room is skipped.
func (s speedLines) wedges(set int) [][3]point {
	out := make([][3]point, 0, speedLinesCount)
	step := 2 * math.Pi / speedLinesCount

	for i := range speedLinesCount {
		angle := (float64(i) + speedLinesAngleJitter*(2*noise(set, i, angleNoise)-1)) * step

		edge, room := s.edgeDistance(angle), s.clearDistance(angle)
		if edge-room < speedLinesMinLength {
			continue
		}

		inner := room + (edge-room-speedLinesMinLength)*speedLinesInnerJitter*noise(set, i, innerNoise)
		half := (speedLinesWidthMin + (speedLinesWidthMax-speedLinesWidthMin)*noise(set, i, widthNoise)) / 2 / edge

		out = append(out, [3]point{
			s.at(angle, inner), s.at(angle-half, s.edgeDistance(angle-half)), s.at(angle+half, s.edgeDistance(angle+half)),
		})
	}

	return out
}

// at is the point at the distance from the middle in the direction of the angle.
func (s speedLines) at(angle, distance float64) point {
	return point{x: s.center.x + distance*math.Cos(angle), y: s.center.y + distance*math.Sin(angle)}
}

// edgeDistance is how far the edge of the frame is from the middle in the direction of the angle.
func (s speedLines) edgeDistance(angle float64) float64 {
	dx, dy := math.Cos(angle), math.Sin(angle)
	distance := math.Inf(1)

	if dx > 0 {
		distance = min(distance, (FrameWidth-s.center.x)/dx)
	} else if dx < 0 {
		distance = min(distance, -s.center.x/dx)
	}

	if dy > 0 {
		distance = min(distance, (FrameHeight-s.center.y)/dy)
	} else if dy < 0 {
		distance = min(distance, -s.center.y/dy)
	}

	return distance
}

// speedLineEvents are the sets of the speed lines of the hook, one event a set, over its first speedLinesDuration;
// the last speedLinesFade they fade out (\1a of each set from its start to its end).
func speedLineEvents(h *ExplicitHook, sel *selection) string {
	lines := speedLinesFor(sel)
	stop := min(h.Start+speedLinesDuration, h.End)
	alphaAt := func(t float64) int {
		share := min(max((t-(stop-speedLinesFade))/speedLinesFade, 0), 1)

		return speedLinesAlpha + int(math.Round(share*(opaque-speedLinesAlpha)))
	}

	var b strings.Builder

	for set, t := 0, h.Start; t < stop; set, t = set+1, t+speedLinesStep {
		end := min(t+speedLinesStep, stop)
		from, to := centiseconds(t), centiseconds(end)

		if to <= from {
			continue
		}

		parts := make([]string, 0, speedLinesCount)
		for _, w := range lines.wedges(set) {
			parts = append(parts, contour(closedPath{start: w[0], segments: []segment{{to: w[1]}, {to: w[2]}}}, false))
		}

		alpha := fmt.Sprintf(`\1a&H%02X&`, alphaAt(t))
		if a := alphaAt(end); a != alphaAt(t) {
			alpha += fmt.Sprintf(`\t(\1a&H%02X&)`, a)
		}

		fmt.Fprintf(&b, "Dialogue: %d,%s,%s,%s,,0,0,0,,{\\an7\\pos(0,0)\\bord0\\shad0\\1c%s%s\\p1}%s{\\p0}\n",
			speedLinesLayer, csTime(from), csTime(to), hookStyleName, assWhite, alpha, strings.Join(parts, " "))
	}

	return b.String()
}

// centiseconds is the time on the centisecond grid of ASS.
func centiseconds(t float64) int {
	return int(math.Round(t * centisecondsPerSecond))
}

// csTime writes centiseconds as an ASS time.
func csTime(cs int) string {
	return formatTime(float64(cs) / centisecondsPerSecond)
}

// The interface of a camera over the teaser (as in the trainer's reel «страхи»): «● REC» with a red dot and the time
// code running from 0, «4K 30» and a battery under the top line on the left, the corners of the frame, the four
// corners of the autofocus frame under the subtitles and «ISO 200 1/60 F1.8» at the bottom left. White Manrope of the
// subtitles' style with its light shadow, cameraSize px.
const (
	cameraLayer = 1
	cameraSize  = 38
	// cameraCharWidth estimates the width of a text, in font sizes a character.
	cameraCharWidth = 0.62
	cameraLeft      = 60.0
	// cameraRowGap: the second row stands this far under the first one (their middles), px.
	cameraRowGap        = 48.0
	cameraDotRadius     = 11.0
	cameraRecX          = 92.0
	cameraTimecodeX     = 190.0
	cameraBatteryX      = 186.0
	cameraBatteryW      = 52.0
	cameraBatteryH      = 24.0
	cameraBatteryNub    = 5.0
	cameraBatteryStroke = 3.0
	cameraBatteryCharge = 0.75
	// cameraEdge: the corners of the frame stand this far from its sides and its top and bottom, px.
	cameraEdgeX = 48.0
	cameraEdgeY = 120.0
	cameraArm   = 90.0
	cameraThick = 6.0
	// The autofocus frame: its middle (in the upper half, under the subtitles), half its side, its arms.
	cameraFocusY     = 760.0
	cameraFocusHalf  = 120.0
	cameraFocusArm   = 44.0
	cameraFocusThick = 5.0
	// cameraTimecodeStep: the time code changes 20 times a second, s.
	cameraTimecodeStep = 0.05
	cameraRec          = "REC"
	cameraFormat       = "4K 30"
	cameraExposure     = "ISO 200 1/60 F1.8"
	cameraDotColor     = "#E53935"
	cameraColor        = "#FFFFFF"
	cornerCount        = 4
	msPerMinute        = 60 * millisPerSecond
	msPerHour          = 60 * msPerMinute
)

// cameraItem is a still element of the interface: the tags after its place and its body (a text or a drawing),
// and its box on the frame (estimated for a text).
type cameraItem struct {
	tags, body string
	box        [2]point
}

// cameraRows are the middles of the two rows under the top line.
func cameraRows(style *Style) (first, second float64) {
	first = float64(topbarBottom(style)+style.Hook.Gap) + cameraSize/2

	return first, first + cameraRowGap
}

// cameraText is a text of the interface by its left middle.
func cameraText(text string, x, y float64) cameraItem {
	width := float64(utf8.RuneCountInString(text)) * cameraCharWidth * cameraSize

	return cameraItem{
		tags: fmt.Sprintf(`\an4\pos(%s,%s)\fs%d\q2`, tenth(x), tenth(y), cameraSize), body: "}" + escapeText(text),
		box: [2]point{{x: x, y: y - cameraSize/2}, {x: x + width, y: y + cameraSize/2}},
	}
}

// cameraDrawing is a drawing of the contours in the color (absolute coordinates) with its box.
func cameraDrawing(color string, box [2]point, contours ...string) cameraItem {
	return cameraItem{
		tags: `\an7\pos(0,0)\bord0\1c` + assOverrideColor(color), body: `\p1}` + strings.Join(contours, " ") + `{\p0}`,
		box: box,
	}
}

// cameraItems are the still elements of the interface.
func cameraItems(style *Style) []cameraItem {
	first, second := cameraRows(style)
	dot := point{x: cameraLeft + cameraDotRadius, y: first}
	bottom := float64(FrameHeight-SafeZoneBottom) - cameraSize

	battery := [2]point{{x: cameraBatteryX, y: second - cameraBatteryH/2}, {x: cameraBatteryX + cameraBatteryW, y: second + cameraBatteryH/2}}
	edges := [2]point{{x: cameraEdgeX, y: cameraEdgeY}, {x: FrameWidth - cameraEdgeX, y: FrameHeight - cameraEdgeY}}
	focus := [2]point{
		{x: FrameWidth/2 - cameraFocusHalf, y: cameraFocusY - cameraFocusHalf},
		{x: FrameWidth/2 + cameraFocusHalf, y: cameraFocusY + cameraFocusHalf},
	}

	return []cameraItem{
		cameraDrawing(cameraDotColor, [2]point{{x: cameraLeft, y: first - cameraDotRadius}, {x: dot.x + cameraDotRadius, y: first + cameraDotRadius}},
			contour(circlePath(dot, cameraDotRadius), false)),
		cameraText(cameraRec, cameraRecX, first),
		cameraText(cameraFormat, cameraLeft, second),
		cameraDrawing(cameraColor, [2]point{battery[0], {x: battery[1].x + cameraBatteryNub, y: battery[1].y}},
			batteryPath(battery)...),
		cameraDrawing(cameraColor, edges, cornerPaths(edges, cameraArm, cameraThick)...),
		cameraDrawing(cameraColor, focus, cornerPaths(focus, cameraFocusArm, cameraFocusThick)...),
		cameraText(cameraExposure, cameraLeft, bottom),
	}
}

// batteryPath is a battery in the box: a ring, a nub on the right and the charge inside.
func batteryPath(box [2]point) []string {
	from, to := box[0], box[1]
	in := cameraBatteryStroke
	nub := cameraBatteryH / 4
	charge := from.x + 2*in + (to.x-from.x-4*in)*cameraBatteryCharge

	return []string{
		contour(rectPath(from, to), false),
		contour(rectPath(point{x: from.x + in, y: from.y + in}, point{x: to.x - in, y: to.y - in}), true),
		contour(rectPath(point{x: to.x, y: from.y + nub}, point{x: to.x + cameraBatteryNub, y: to.y - nub}), false),
		contour(rectPath(point{x: from.x + 2*in, y: from.y + 2*in}, point{x: charge, y: to.y - 2*in}), false),
	}
}

// cornerPaths are the four L-shaped corners of the box, arm long and thick wide, inside it.
func cornerPaths(box [2]point, arm, thick float64) []string {
	out := make([]string, 0, cornerCount)

	for _, c := range []struct {
		at     point
		dx, dy float64
	}{
		{at: box[0], dx: 1, dy: 1},
		{at: point{x: box[1].x, y: box[0].y}, dx: -1, dy: 1},
		{at: box[1], dx: -1, dy: -1},
		{at: point{x: box[0].x, y: box[1].y}, dx: 1, dy: -1},
	} {
		p := func(u, v float64) point { return point{x: c.at.x + c.dx*u, y: c.at.y + c.dy*v} }
		out = append(out, contour(closedPath{start: p(0, 0), segments: []segment{
			{to: p(arm, 0)}, {to: p(arm, thick)}, {to: p(thick, thick)}, {to: p(thick, arm)}, {to: p(0, arm)},
		}}, false))
	}

	return out
}

// cameraEvents are the interface of a camera over the span: the still elements and the time code from 0 at its start.
func cameraEvents(span ExplicitSpan, style *Style) string {
	from, to := centiseconds(span.Start), centiseconds(span.End)
	if to <= from {
		return ""
	}

	var b strings.Builder

	for _, item := range cameraItems(style) {
		fmt.Fprintf(&b, "Dialogue: %d,%s,%s,%s,,0,0,0,,{%s%s\n", cameraLayer, csTime(from), csTime(to), mainStyleName,
			item.tags, item.body)
	}

	first, _ := cameraRows(style)
	step := centiseconds(cameraTimecodeStep)

	for cs := from; cs < to; cs += step {
		item := cameraText(timecode((cs-from)*millisPerSecond/centisecondsPerSecond), cameraTimecodeX, first)
		fmt.Fprintf(&b, "Dialogue: %d,%s,%s,%s,,0,0,0,,{%s%s\n", cameraLayer, csTime(cs), csTime(min(cs+step, to)),
			mainStyleName, item.tags, item.body)
	}

	return b.String()
}

// timecode writes milliseconds as a camera does: 00:00:00.000.
func timecode(ms int) string {
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/msPerHour, ms%msPerHour/msPerMinute, ms%msPerMinute/millisPerSecond,
		ms%millisPerSecond)
}
