package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal"
	"github.com/Prokud1n/ai-agents/internal/reel"
)

const (
	transcribeName  = "transcribe"
	transcribeUsage = "reel transcribe -in SRC -out DIR [-lang ru] [-force]"
)

type transcribeOptions struct {
	in    string
	out   string
	lang  string
	force bool
}

// transcribeCommand makes the source directory of a run: transcript.json, levels.json, source.json. It needs ffmpeg
// and ffprobe in PATH and OPENAI_API_KEY.
func transcribeCommand() command {
	return command{
		name:    transcribeName,
		usage:   transcribeUsage,
		summary: "Whisper, sound levels and ffprobe of the source → transcript.json, levels.json, source.json",
		run:     runTranscribe,
	}
}

func runTranscribe(ctx context.Context, args []string, out *streams) error {
	opts, err := parseTranscribeFlags(args, out.stderr)
	if err != nil {
		return err
	}

	var preparer *reel.Preparer

	// Only the dependency graph is built; app.Start is not called (see internal/reel.go).
	app := fx.New(append(internal.DeclareReelTranscribeOptions(), fx.Populate(&preparer))...)
	if err := app.Err(); err != nil {
		return fmt.Errorf("failed to build application: %w", err)
	}

	result, err := preparer.Prepare(ctx, &reel.PrepareData{Source: opts.in, Dir: opts.out, Language: opts.lang, Force: opts.force})
	if err != nil {
		return err
	}

	return printPrepared(out.stdout, result)
}

func parseTranscribeFlags(args []string, output io.Writer) (transcribeOptions, error) {
	var opts transcribeOptions

	fs := newFlagSet(transcribeName, transcribeUsage, output)
	fs.StringVar(&opts.in, "in", "", "source video (required)")
	fs.StringVar(&opts.out, "out", "", "source directory of the run, edits/<slug> (required)")
	fs.StringVar(&opts.lang, "lang", "", "speech language, ISO 639-1 (default WHISPER_LANGUAGE, ru)")
	fs.BoolVar(&opts.force, "force", false,
		"replace an existing transcript.json (its word ids change: the cut.json of the rounds no longer fit)")

	if err := parseFlags(fs, args); err != nil {
		return transcribeOptions{}, err
	}

	if err := requireFlag(fs, "in", opts.in); err != nil {
		return transcribeOptions{}, err
	}

	if err := requireFlag(fs, "out", opts.out); err != nil {
		return transcribeOptions{}, err
	}

	return opts, nil
}

func printPrepared(w io.Writer, r *reel.PrepareResult) error {
	var b strings.Builder

	fmt.Fprintf(&b, "Слов: %d, длительность исходника: %.1f с\n", r.Words, r.Duration)

	switch {
	case r.Marked:
		b.WriteString("Все файлы уже были: Whisper не вызывался, в transcript.json отмечены подозрительные слова (id те же)\n")
	case r.Reused:
		b.WriteString("transcript.json уже был: Whisper не вызывался, досчитаны недостающие файлы\n")
	}

	fmt.Fprintf(&b, "Подозрительных слов (suspect): %d\n", r.Suspects)

	if !r.Contrast {
		b.WriteString("Звук без контраста речи и тишины: порога речи нет (threshold 0)\n")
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
