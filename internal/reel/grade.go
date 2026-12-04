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

// sourceLight is the luma of the source (source.json, or measured by render) and whether its thirds are the frame's.
type sourceLight struct {
	luma   ffmpeg.Luma
	thirds bool
}

// lightOf is the light of the luma of a source of the display aspect (width over height, 0 unknown: as tall as 9:16).
func lightOf(l *Luma, aspect float64) *sourceLight {
	if l == nil {
		return nil
	}

	return &sourceLight{
		luma:   ffmpeg.Luma{Mean: l.Mean, Top: l.Top, Bottom: l.Bottom},
		thirds: aspect <= verticalAspect*(1+aspectTolerance),
	}
}

// measured: the luma is known (a mean above 0, no NaN).
func (l *sourceLight) measured() bool {
	return l != nil && l.luma.Mean > 0 && !math.IsNaN(l.luma.Mean+l.luma.Top+l.luma.Bottom)
}

// fitGrade is the grade of the frame of a source of the light (nil or not measured: the preset — gradeTop and the
// product's -0.3 EV): the shadow of the top (topFor), and the weakest exposure curve (steps of exposureStep, down to
// gradeExposure) that with it brings the estimated mean of the reel to reelLevel. A source at brightSource or darker
// keeps its exposure; the shadow fades out from brightSource to darkSource, under which only the warmth is left.
func fitGrade(light *sourceLight) *ffmpeg.Grade {
	if !light.measured() {
		return &ffmpeg.Grade{Exposure: presetExposure, Warmth: renderWarmth, Top: gradeTop}
	}

	grade := &ffmpeg.Grade{Warmth: renderWarmth}
	luma := light.luma

	if luma.Mean <= brightSource || luma.Mean >= lumaWhite {
		grade.Top = roundHundredths(topFor(grade.Exposure, light))

		return grade
	}

	steps := int(math.Round(-gradeExposure / exposureStep))
	for i := range steps + 1 {
		grade.Exposure = roundHundredths(float64(-i) * exposureStep)
		grade.Top = roundHundredths(topFor(grade.Exposure, light))

		if grade.Graded(luma).Mean <= reelLevel {
			break
		}
	}

	return grade
}

// presetExposure is the exposure of a source whose luma is unknown (the product's MEDIA_WORKER_GRADE_EXPOSURE).
const presetExposure = -0.3

// topFor is the shadow of the top of the frame under the exposure: gradeTop at least, stronger when without it the
// upper third of the reel would not be topGap darker than its lower third, at most maxFittedTop, faded by the
// brightness of the source (shadowShare); never so strong that the estimated mean falls under reelFloor. A source whose
// thirds are not the frame's gets gradeTop.
func topFor(exposure float64, light *sourceLight) float64 {
	share := shadowShare(light.luma.Mean)
	if !light.thirds {
		return share * gradeTop
	}

	open := (&ffmpeg.Grade{Exposure: exposure}).Graded(light.luma)
	dark := (&ffmpeg.Grade{Exposure: exposure, Top: 1}).Graded(light.luma)

	need := gradeTop
	if open.Top > dark.Top {
		need = math.Max(gradeTop, (open.Top-(open.Bottom-topGap))/(open.Top-dark.Top))
	}

	need = math.Min(need, maxFittedTop) * share

	if open.Mean > dark.Mean {
		need = math.Min(need, math.Max(0, (open.Mean-reelFloor)/(open.Mean-dark.Mean)))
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

// gradeNote is the line «Цвет кадра» of the render log: the grade and what it gives the reel by the estimate.
func gradeNote(grade *ffmpeg.Grade, light *sourceLight) string {
	head := fmt.Sprintf("Цвет кадра: экспозиция %.2f EV, тепло +%d, верх кадра темнее на %.0f%%", grade.Exposure,
		grade.Warmth, grade.Top*percent)

	switch {
	case !light.measured():
		return head + " (яркость исходника неизвестна — пресет)"
	case !light.thirds:
		return head + " (кадр с полями сверху и снизу — тень как задана)"
	}

	l, graded := light.luma, grade.Graded(light.luma)

	return head + fmt.Sprintf(" (исходник: средняя %.0f, верх/середина/низ %.0f/%.0f/%.0f; в рилсе ожидается "+
		"средняя %.0f, верх/середина/низ %.0f/%.0f/%.0f)", l.Mean, l.Top, l.Middle(), l.Bottom, graded.Mean,
		graded.Top, graded.Middle(), graded.Bottom)
}
