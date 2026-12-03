package main

import (
	"context"
	"fmt"
	"io"

	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal"
	"github.com/Prokud1n/ai-agents/internal/reel"
)

const (
	measureName  = "measure"
	measureUsage = "reel measure -dir VDIR"
)

// measureCommand measures reel.mp4 of a round: loudness, pauses, the sound at the joints, the lag of the texts and
// the luma → VDIR/measure.json. It needs ffmpeg and ffprobe in PATH.
func measureCommand() command {
	return command{
		name:    measureName,
		usage:   measureUsage,
		summary: "measure reel.mp4 of the round → measure.json",
		run:     runMeasure,
	}
}

func runMeasure(ctx context.Context, args []string, out *streams) error {
	dir, err := parseDirFlag(measureName, measureUsage, args, out.stderr)
	if err != nil {
		return err
	}

	measurer, err := build[*reel.Measurer](internal.DeclareReelMeasureOptions())
	if err != nil {
		return err
	}

	result, err := measurer.Measure(ctx, dir)
	if err != nil {
		return err
	}

	return printMeasured(out.stdout, result)
}

// build makes the dependency graph of a command and returns its service; app.Start is not called (see internal/reel.go).
func build[T any](options []fx.Option) (T, error) {
	var service T

	app := fx.New(append(options, fx.Populate(&service))...)
	if err := app.Err(); err != nil {
		var zero T

		return zero, fmt.Errorf("failed to build application: %w", err)
	}

	return service, nil
}

// parseDirFlag parses the only flag of measure and retranscribe: -dir, the round directory.
func parseDirFlag(name, usage string, args []string, output io.Writer) (string, error) {
	var dir string

	fs := newFlagSet(name, usage, output)
	fs.StringVar(&dir, "dir", "", "round directory with reel.mp4 and timeline.json, edits/<slug>/vN (required)")

	if err := parseFlags(fs, args); err != nil {
		return "", err
	}

	if err := requireFlag(fs, "dir", dir); err != nil {
		return "", err
	}

	return dir, nil
}

func printMeasured(w io.Writer, r *reel.MeasureResult) error {
	m := r.Measure

	summary := fmt.Sprintf("%s\nдлина %.2f с, пауз > %.2f с: %d, стыков: %d (речь на разрезе: %d)\n",
		r.Path, m.Duration, reel.MinPause, len(m.Pauses), len(m.Joints), speechAtCuts(m.Joints))

	if m.Loudness != nil {
		summary += fmt.Sprintf("громкость %.1f LUFS, true peak %.1f dBTP, LRA %.1f LU\n",
			m.Loudness.Integrated, m.Loudness.TruePeak, m.Loudness.LRA)
	}

	summary += fmt.Sprintf("порог речи %.1f dBFS: %s\n", r.Threshold, thresholdTexts[r.ThresholdSource])

	bySound, lags := soundOnsets(m)
	summary += fmt.Sprintf("лагов субтитров и заголовков по звуку: %d из %d (остальные — по Whisper, не доказательство)\n",
		bySound, lags)

	if _, err := io.WriteString(w, summary); err != nil {
		return fmt.Errorf("failed to write summary: %w", err)
	}

	return nil
}

// thresholdTexts explain measure.json threshold_source.
var thresholdTexts = map[reel.ThresholdSource]string{
	reel.SourceShiftedThreshold: "порог исходника, сдвинутый на разницу громкости рилс и исходника",
	reel.ReelThreshold:          "по уровням рилс (нет levels.json или громкости исходника)",
	reel.NoThreshold:            "нет: в звуке не различить речь и тишину — пауз и речи на разрезах нет, лаги по Whisper",
}

// soundOnsets counts the lags whose onset was found by the sound, of all the lags.
func soundOnsets(m *reel.Measure) (bySound, lags int) {
	for _, s := range m.Subtitles {
		if s.Onset == reel.SoundOnsetSource {
			bySound++
		}
	}

	for _, t := range m.Titles {
		if t.Onset == reel.SoundOnsetSource {
			bySound++
		}
	}

	return bySound, len(m.Subtitles) + len(m.Titles)
}

func speechAtCuts(joints []reel.MeasureJoint) int {
	n := 0

	for _, j := range joints {
		if j.SpeechAtCut {
			n++
		}
	}

	return n
}
