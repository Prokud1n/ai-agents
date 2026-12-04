package reel

import (
	"fmt"
	"math"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// The colour of the frame of reel render (W2.2), the mechanics of the product's T3.25/T3.28 (ffmpeg.Grade: the
// exposure curve of the midtones, the warmth, the shadow of the top) fitted to the luma of the source. The trainer's
// reel is darker than ours by the thirds of the frame, Y′ top/middle/bottom about 78 / 124 / 94 (the reel of W1 —
// 158 / 142 / 97, as the source): the white and the peach texts in the upper third read on the light wall only when
// it is in shadow.
const (
	// gradeExposure is the strongest exposure curve, EV (the power 1.5: a stronger one crushes the shadows); the fit
	// takes the weakest that brings the reel to reelLevel.
	gradeExposure = -0.5
	// gradeTop: the top edge of the frame loses at least this share of its light (the product's 30 %).
	gradeTop = 0.3
	// reelLevel: the estimated mean of the reel (ffmpeg.Grade.Graded) at or under it — the trainer's 98.
	reelLevel    = 99.0
	exposureStep = 0.01
	// reelFloor: the shadow of the top never takes the estimated mean under it.
	reelFloor = 96.0
	// topGap: the upper third of the reel is estimated this much darker than its lower third (the trainer's 78 over 94).
	topGap = 16.0
	// maxFittedTop: the top edge of the frame loses at most this share of its light (ffmpeg takes 80 % at most).
	maxFittedTop = 0.7
	// brightSource: a source of this mean or darker keeps its exposure; darkSource: a darker one is not darkened at
	// all (only warmed). Between them the shadow of the top grows with the brightness.
	brightSource = 110.0
	darkSource   = 100.0
	// lumaWhite is the white of the limited range.
	lumaWhite = 235.0
	// verticalAspect of the reel's frame, 9:16, and the tolerance of a source "as tall" as it: a wider source is padded
	// with bars above and below (BurnExplicit fits with pad), its thirds are not the frame's.
	verticalAspect  = 9.0 / 16
	aspectTolerance = 0.02
	// hundredths keep two decimals of the exposure and of the shadow: the log and the graph show the same numbers.
	hundredths = 100
	percent    = 100
)

// maxZoomedDrop: the shadow of the zoomed pieces may take them under reelFloor when the plain ones make up for it in
// the mean of the reel (the product's T3.30), but their mean is never more than this under the plain pieces — the
// light does not jump at a joint where the framing changes.
const maxZoomedDrop = 6.0

// sourceLight is the luma of the source (source.json, or measured by render; Zoomed — the window of the zoom of the
// reel, measured by render when pieces are shown closer) and whether its thirds are the frame's.
type sourceLight struct {
	luma   ffmpeg.Luma
	thirds bool
}

// lightOf is the light of the luma of a source of the display aspect (width over height, 0 unknown: as tall as 9:16).
func lightOf(l *ffmpeg.Luma, aspect float64) *sourceLight {
	if l == nil {
		return nil
	}

	return &sourceLight{luma: *l, thirds: aspect <= verticalAspect*(1+aspectTolerance)}
}

// measured: the luma is known (a mean above 0, no NaN).
func (l *sourceLight) measured() bool {
	return l != nil && validLuma(&l.luma)
}

func validLuma(l *ffmpeg.Luma) bool {
	return l.Mean > 0 && !math.IsNaN(l.Mean+l.Top+l.Bottom)
}

// zoomed is the luma of the zoom window when the zoomed pieces get a shadow of their own: measured, the thirds are the
// frame's and zoomShare of the reel is zoomed; nil otherwise.
func (l *sourceLight) zoomed(zoomShare float64) *ffmpeg.Luma {
	if zoomShare <= 0 || !l.measured() || !l.thirds || l.luma.Zoomed == nil || !validLuma(l.luma.Zoomed) {
		return nil
	}

	return l.luma.Zoomed
}

// reel is the estimate of the whole reel under the grade: with the zoomed pieces (ffmpeg.Grade.Reel) when they count.
func (l *sourceLight) reel(grade *ffmpeg.Grade, zoomShare float64) ffmpeg.Luma {
	if l.zoomed(zoomShare) == nil {
		return grade.Graded(l.luma)
	}

	return grade.Reel(l.luma, zoomShare)
}

// fitGrade is the grade of the frame of a source of the light (nil or not measured: the preset — gradeTop and the
// product's -0.3 EV) in a reel whose zoomShare of the time is shown closer: the shadows of the top (fitTops), and the
// weakest exposure curve (steps of exposureStep, down to gradeExposure) that with them brings the estimated mean of the
// reel to reelLevel. A source at brightSource or darker keeps its exposure; the shadow fades out from brightSource to
// darkSource, under which only the warmth is left.
func fitGrade(light *sourceLight, zoomShare float64) *ffmpeg.Grade {
	if !light.measured() {
		return &ffmpeg.Grade{Exposure: presetExposure, Warmth: renderWarmth, Top: gradeTop}
	}

	grade := &ffmpeg.Grade{Warmth: renderWarmth}

	if mean := light.luma.Mean; mean <= brightSource || mean >= lumaWhite {
		fitTops(grade, light, zoomShare)

		return grade
	}

	steps := int(math.Round(-gradeExposure / exposureStep))
	for i := range steps + 1 {
		grade.Exposure = roundHundredths(float64(-i) * exposureStep)
		fitTops(grade, light, zoomShare)

		if light.reel(grade, zoomShare).Mean <= reelLevel {
			break
		}
	}

	return grade
}

// presetExposure is the exposure of a source whose luma is unknown (the product's MEDIA_WORKER_GRADE_EXPOSURE).
const presetExposure = -0.3

// fitTops sets the shadows of the top under the exposure of the grade: of the frame (topFor of the source) and, when
// the zoomed pieces count and need another one, of the zoomed pieces (topFor of the zoom window down to zoomedFloor:
// closer the upper third shows less of the light wall — the thirds of the zoomed pieces came out equal under the
// shadow of the frame in the product, T3.30).
func fitTops(grade *ffmpeg.Grade, light *sourceLight, zoomShare float64) {
	grade.Top, grade.ZoomTop = roundHundredths(topFor(grade.Exposure, light, &light.luma, reelFloor)), nil

	window := light.zoomed(zoomShare)
	if window == nil {
		return
	}

	zoomTop := roundHundredths(topFor(grade.Exposure, light, window, zoomedFloor(grade, light, zoomShare)))
	if zoomTop != grade.Top {
		grade.ZoomTop = &zoomTop
	}
}

// zoomedFloor is the mean the shadow of the zoomed pieces may take them down to: what keeps the estimated mean of
// the reel at reelFloor with the plain pieces under the shadow of the grade's Top, and not more than maxZoomedDrop
// under the plain pieces.
func zoomedFloor(grade *ffmpeg.Grade, light *sourceLight, zoomShare float64) float64 {
	plain := grade.Graded(light.luma).Mean

	return math.Max((reelFloor-(1-zoomShare)*plain)/zoomShare, plain-maxZoomedDrop)
}

// topFor is the shadow of the top of a picture of the luma (the frame or the zoom window of the source of the light)
// under the exposure: gradeTop at least, stronger when without it the upper third would not be topGap darker than the
// lower third, at most maxFittedTop, faded by the brightness of the source (shadowShare); never so strong that the
// estimated mean of the picture falls under floor. A source whose thirds are not the frame's gets gradeTop.
func topFor(exposure float64, light *sourceLight, luma *ffmpeg.Luma, floor float64) float64 {
	share := shadowShare(light.luma.Mean)
	if !light.thirds {
		return share * gradeTop
	}

	open := (&ffmpeg.Grade{Exposure: exposure}).Graded(*luma)
	dark := (&ffmpeg.Grade{Exposure: exposure, Top: 1}).Graded(*luma)

	need := gradeTop
	if open.Top > dark.Top {
		need = math.Max(gradeTop, (open.Top-(open.Bottom-topGap))/(open.Top-dark.Top))
	}

	need = math.Min(need, maxFittedTop) * share

	if open.Mean > dark.Mean {
		need = math.Min(need, math.Max(0, (open.Mean-floor)/(open.Mean-dark.Mean)))
	}

	return need
}

// shadowShare of the shadow of the top a source of the mean gets: none at darkSource, all of it from brightSource.
func shadowShare(mean float64) float64 {
	return math.Min(1, math.Max(0, (mean-darkSource)/(brightSource-darkSource)))
}

func roundHundredths(v float64) float64 {
	return math.Round(v*hundredths) / hundredths
}

// gradeNote is the line «Цвет кадра» of the render log: the grade and what it gives the reel by the estimate (with
// zoomShare of it shown closer: the pieces without and with the zoom).
func gradeNote(grade *ffmpeg.Grade, light *sourceLight, zoomShare float64) string {
	head := fmt.Sprintf("Цвет кадра: экспозиция %.2f EV, тепло +%d, верх кадра темнее на %.0f%%", grade.Exposure,
		grade.Warmth, grade.Top*percent)

	switch {
	case !light.measured():
		return head + " (яркость исходника неизвестна — пресет)"
	case !light.thirds:
		return head + " (кадр с полями сверху и снизу — тень как задана)"
	}

	l, graded := light.luma, light.reel(grade, zoomShare)
	note := head + fmt.Sprintf(" (исходник: средняя %.0f, верх/середина/низ %.0f/%.0f/%.0f; в рилсе ожидается "+
		"средняя %.0f, верх/середина/низ %.0f/%.0f/%.0f)", l.Mean, l.Top, l.Middle(), l.Bottom, graded.Mean,
		graded.Top, graded.Middle(), graded.Bottom)

	if zoomShare <= 0 {
		return note
	}

	window := light.zoomed(zoomShare)
	if window == nil {
		return note + fmt.Sprintf("; зум на %.0f%% рилса — окно зума не измерено, тень как у кадра", zoomShare*percent)
	}

	plain, closer := grade.Graded(l), grade.Zoomed().Graded(*window)

	return note + fmt.Sprintf("; зум на %.0f%% рилса: без зума верх/низ %.0f/%.0f, с зумом %.0f/%.0f, тень на кусках "+
		"с зумом %.0f%%", zoomShare*percent, plain.Top, plain.Bottom, closer.Top, closer.Bottom,
		grade.Zoomed().Top*percent)
}

// framingZoom is the share of the reel shown closer (a scale over 1, as the render rounds it) and the scale of the zoom
// window measured for it: the most used of those scales (by time); 0, noZoom without such pieces. The window is
// measured at that one scale, but the shadow of the zoomed pieces it gives (Grade.ZoomTop) is laid over every piece
// shown closer, whatever its scale (ffmpeg: the spans of the framing over 1) — the scales of a reel are near (1.3 of the
// hook and the close-ups), a piece at another one gets an estimate of a near window.
func framingZoom(spans []ffmpeg.FrameSpan) (share, zoom float64) {
	total := 0.0
	byZoom := map[float64]float64{}

	for _, s := range spans {
		total += s.End - s.Start

		if z := math.Round(s.Zoom*zoomRounding) / zoomRounding; z > noZoom {
			byZoom[z] += s.End - s.Start
		}
	}

	zoom, closer := noZoom, 0.0

	for z, d := range byZoom {
		closer += d

		if d > byZoom[zoom] || (d == byZoom[zoom] && z > zoom) {
			zoom = z
		}
	}

	if total <= 0 {
		return 0, noZoom
	}

	return closer / total, zoom
}

// zoomRounding: the render rounds the scales of the framing to 0.05 (ffmpeg's zoomStep).
const zoomRounding = 20
