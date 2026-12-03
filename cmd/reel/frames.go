package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Prokud1n/ai-agents/internal"
	"github.com/Prokud1n/ai-agents/internal/reel"
)

const (
	framesName  = "frames"
	framesUsage = "reel frames -dir DIR [-at 12.5,30]"
)

var errBadMoment = errors.New("bad moment")

// float64Bits is the bit size of strconv.ParseFloat.
const float64Bits = 64

type framesOptions struct {
	dir string
	at  []float64
}

// framesCommand makes the contact sheets: of a round (DIR with timeline.json) → DIR/frames/joints.png, text.png,
// overview.png (and extra.png with -at); of the source (DIR of the run, no timeline.json) → DIR/look/frames-<T>.png
// at the -at moments of the source. The paths of the sheets go to stdout. It needs ffmpeg and ffprobe in PATH.
func framesCommand() command {
	return command{
		name:    framesName,
		usage:   framesUsage,
		summary: "contact sheets of the joints, texts and the whole reel → VDIR/frames/ (of the source: DIR/look/)",
		run:     runFrames,
	}
}

func runFrames(ctx context.Context, args []string, out *streams) error {
	opts, err := parseFramesFlags(args, out.stderr)
	if err != nil {
		return err
	}

	framer, err := build[*reel.Framer](internal.DeclareReelFramesOptions())
	if err != nil {
		return err
	}

	result, err := framer.Frames(ctx, &reel.FramesData{Dir: opts.dir, At: opts.at})
	if err != nil {
		return err
	}

	var warnings, sheets strings.Builder

	for _, w := range result.Warnings {
		warnings.WriteString("warning: " + w + "\n")
	}

	for _, s := range result.Sheets {
		sheets.WriteString(s + "\n")
	}

	_, _ = io.WriteString(out.stderr, warnings.String()) // best effort: the warnings are in the log too

	if _, err := io.WriteString(out.stdout, sheets.String()); err != nil {
		return fmt.Errorf("failed to write the sheets: %w", err)
	}

	return nil
}

func parseFramesFlags(args []string, output io.Writer) (framesOptions, error) {
	var (
		opts framesOptions
		at   string
	)

	fs := newFlagSet(framesName, framesUsage, output)
	fs.StringVar(&opts.dir, "dir", "", "round directory edits/<slug>/vN, or the run edits/<slug> for frames of the source (required)")
	fs.StringVar(&at, "at", "", "extra moments, seconds separated by commas: of the reel, or of the source without timeline.json")

	if err := parseFlags(fs, args); err != nil {
		return framesOptions{}, err
	}

	if err := requireFlag(fs, "dir", opts.dir); err != nil {
		return framesOptions{}, err
	}

	moments, err := parseMoments(at)
	if err != nil {
		fs.Usage()

		return framesOptions{}, fmt.Errorf("failed to parse flags: %w: -at: %w", errUsage, err)
	}

	opts.at = moments

	return opts, nil
}

// parseMoments reads "12.5,30" into seconds; empty — none. A moment must be a number ≥ 0.
func parseMoments(s string) ([]float64, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}

	parts := strings.Split(s, ",")
	out := make([]float64, 0, len(parts))

	for _, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), float64Bits)
		if err != nil || v < 0 {
			return nil, fmt.Errorf("%w: %q", errBadMoment, p)
		}

		out = append(out, v)
	}

	return out, nil
}
