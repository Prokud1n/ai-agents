package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal"
	"github.com/Prokud1n/ai-agents/internal/reel"
)

const (
	renderName  = "render"
	renderUsage = "reel render -cut CUT -out VDIR"
)

type renderOptions struct {
	cut string
	out string
}

// renderCommand renders cut.json exactly: reel.mp4 and timeline.json in the round directory VDIR, whose parent is the
// source directory (transcript.json, levels.json, src.*). It needs ffmpeg with libass and the fonts
// (SUBTITLES_FONTS_DIR). An invalid cut.json gets its errors on stdout, one a line (exit code 1), as validate.
func renderCommand() command {
	return command{
		name:    renderName,
		usage:   renderUsage,
		summary: "render cut.json exactly → reel.mp4, timeline.json",
		run:     runRender,
	}
}

func runRender(ctx context.Context, args []string, out *streams) error {
	opts, err := parseRenderFlags(args, out.stderr)
	if err != nil {
		return err
	}

	var renderer *reel.Renderer

	// Only the dependency graph is built; app.Start is not called (see internal/reel.go).
	app := fx.New(append(internal.DeclareReelRenderOptions(), fx.Populate(&renderer))...)
	if err := app.Err(); err != nil {
		return fmt.Errorf("failed to build application: %w", err)
	}

	result, err := renderer.Render(ctx, &reel.RenderData{Cut: opts.cut, Out: opts.out})

	var invalid *reel.InvalidCutError
	if errors.As(err, &invalid) {
		if err := printErrors(out.stdout, invalid.Errors); err != nil {
			return err
		}

		return fmt.Errorf("%w: %d errors", errInvalidCut, len(invalid.Errors))
	}

	if err != nil {
		return err
	}

	return printRendered(out.stdout, result)
}

func parseRenderFlags(args []string, output io.Writer) (renderOptions, error) {
	var opts renderOptions

	fs := newFlagSet(renderName, renderUsage, output)
	fs.StringVar(&opts.cut, "cut", "", "cut.json of a round, edits/<slug>/vN/cut.json (required)")
	fs.StringVar(&opts.out, "out", "", "round directory for reel.mp4 and timeline.json, edits/<slug>/vN (required)")

	if err := parseFlags(fs, args); err != nil {
		return renderOptions{}, err
	}

	if err := requireFlag(fs, "cut", opts.cut); err != nil {
		return renderOptions{}, err
	}

	if err := requireFlag(fs, "out", opts.out); err != nil {
		return renderOptions{}, err
	}

	return opts, nil
}

func printRendered(w io.Writer, r *reel.RenderResult) error {
	var b strings.Builder

	t := r.Timeline
	fmt.Fprintf(&b, "Рилс: %.2f с, %s кадр/с, частей %d, стыков %d, субтитров %d, заголовков %d\n",
		t.Duration, t.FPS, len(t.Parts), len(t.Joints), len(t.Subtitles), len(t.Titles))

	if t.Loudness != nil {
		fmt.Fprintf(&b, "Громкость: %.1f LUFS, true peak %.1f dBTP\n", t.Loudness.Integrated, t.Loudness.TruePeak)
	} else {
		b.WriteString("Громкость: не измерена\n")
	}

	for _, f := range r.FontFallbacks {
		b.WriteString("Шрифт подменён: " + f + "\n")
	}

	b.WriteString("Файлы:\n")

	for _, f := range r.Files {
		b.WriteString("- " + f + "\n")
	}

	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("failed to write summary: %w", err)
	}

	return nil
}
