package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/Prokud1n/ai-agents/internal/reel"
)

const (
	validateName  = "validate"
	validateUsage = "reel validate -cut CUT [-dir DIR]"
)

var errInvalidCut = errors.New("cut.json is invalid")

type validateOptions struct {
	cut string
	dir string
}

// validateCommand checks cut.json against transcript.json: the errors (reel.Validate and the lines too wide for the
// frame, reel.WidthErrors) go to stdout one a line (exit code 1), a valid cut gets a summary; the warnings
// (reel.Warnings) go first, «warning: » a line, and never fail it.
func validateCommand() command {
	return command{
		name:    validateName,
		usage:   validateUsage,
		summary: "check cut.json against transcript.json of DIR (default: the parent of the round directory of CUT)",
		run:     runValidate,
	}
}

func runValidate(_ context.Context, args []string, out *streams) error {
	opts, err := parseValidateFlags(args, out.stderr)
	if err != nil {
		return err
	}

	transcript, err := reel.Load[reel.Transcript](filepath.Join(opts.dir, reel.TranscriptFile))
	if err != nil {
		return err
	}

	var errs []error

	cut, err := reel.LoadCut(opts.cut)
	if err != nil {
		errs = []error{err}
	} else {
		errs = append(reel.Validate(cut, transcript), reel.WidthErrors(cut)...)

		if err := printWarnings(out.stdout, reel.Warnings(cut, transcript)); err != nil {
			return err
		}
	}

	if len(errs) > 0 {
		if err := printErrors(out.stdout, errs); err != nil {
			return err
		}

		return fmt.Errorf("%w: %d errors", errInvalidCut, len(errs))
	}

	return printValid(out.stdout, cut, transcript)
}

func parseValidateFlags(args []string, output io.Writer) (validateOptions, error) {
	var opts validateOptions

	fs := newFlagSet(validateName, validateUsage, output)
	fs.StringVar(&opts.cut, "cut", "", "cut.json of a round, edits/<slug>/vN/cut.json (required)")
	fs.StringVar(&opts.dir, "dir", "", "source directory with transcript.json (default: the parent of the round directory)")

	if err := parseFlags(fs, args); err != nil {
		return validateOptions{}, err
	}

	if err := requireFlag(fs, "cut", opts.cut); err != nil {
		return validateOptions{}, err
	}

	if opts.dir == "" {
		opts.dir = filepath.Dir(filepath.Dir(opts.cut))
	}

	return opts, nil
}

func printErrors(w io.Writer, errs []error) error {
	var b strings.Builder

	for _, err := range errs {
		b.WriteString(err.Error() + "\n")
	}

	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("failed to write errors: %w", err)
	}

	return nil
}

// warningPrefix starts a line of a warning of reel validate.
const warningPrefix = "warning: "

func printWarnings(w io.Writer, warnings []string) error {
	var b strings.Builder

	for _, warning := range warnings {
		b.WriteString(warningPrefix + warning + "\n")
	}

	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("failed to write warnings: %w", err)
	}

	return nil
}

func printValid(w io.Writer, cut *reel.Cut, t *reel.Transcript) error {
	summary := fmt.Sprintf("ok: кусков %d, субтитров %d, заголовков %d, длина рилс по словам %.1f с\n",
		len(cut.Segments), len(cut.Subtitles), len(cut.Titles), reel.ReelLength(cut, t))

	if _, err := io.WriteString(w, summary); err != nil {
		return fmt.Errorf("failed to write summary: %w", err)
	}

	return nil
}
