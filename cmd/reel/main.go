// Command reel is the set of tools of the editor workflow (W1): the agents decide what goes into a reel and write
// cut.json, the commands execute and measure:
//
//	reel <command> [flags]
//
// Each command is declared in its own file (transcribe.go, validate.go, render.go …) and listed in commands.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
)

// Exit codes: exitInvalid — cut.json is invalid (reel validate), exitUsage — no or unknown command or bad flags,
// exitFailure — the command failed (missing files, ffmpeg, Whisper …).
const (
	exitOK      = 0
	exitInvalid = 1
	exitUsage   = 2
	exitFailure = 3
)

// errUsage marks the errors of the command line (exitUsage).
var errUsage = errors.New("invalid command line")

// helpCommand prints the usage.
const helpCommand = "help"

var errNotImplemented = errors.New("not implemented yet (W1.2/W1.3)")

// command is a subcommand: run gets the arguments after its name.
type command struct {
	name string
	// usage is the synopsis: "reel validate -cut CUT [-dir DIR]".
	usage   string
	summary string
	run     func(ctx context.Context, args []string, out *streams) error
}

// streams are where a command writes: the result to stdout, the logs and errors to stderr.
type streams struct {
	stdout io.Writer
	stderr io.Writer
}

// commands are the subcommands in the order of the usage. A new command is a file with its constructor, added here.
func commands() []command {
	return []command{
		transcribeCommand(),
		validateCommand(),
		renderCommand(),
		measureCommand(),
		retranscribeCommand(),
		framesCommand(),
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], &streams{stdout: os.Stdout, stderr: os.Stderr})

	stop()
	os.Exit(code)
}

// run dispatches args to a command and returns the exit code.
func run(ctx context.Context, args []string, out *streams) int {
	if len(args) == 0 {
		printUsage(out.stderr)

		return exitUsage
	}

	name := args[0]
	if name == helpCommand || name == "-h" || name == "-help" || name == "--help" {
		printUsage(out.stdout)

		return exitOK
	}

	all := commands()

	i := slices.IndexFunc(all, func(c command) bool { return c.name == name })
	if i < 0 {
		fmt.Fprintf(out.stderr, "reel: unknown command %q\n", name)
		printUsage(out.stderr)

		return exitUsage
	}

	err := all[i].run(ctx, args[1:], out)

	if err == nil || errors.Is(err, flag.ErrHelp) {
		return exitOK
	}

	fmt.Fprintf(out.stderr, "reel %s: %v\n", name, err)

	switch {
	case errors.Is(err, errInvalidCut):
		return exitInvalid
	case errors.Is(err, errUsage):
		return exitUsage
	default:
		return exitFailure
	}
}

func printUsage(w io.Writer) {
	var b strings.Builder

	b.WriteString("usage: reel <command> [flags]\n\ncommands:\n")

	for _, c := range commands() {
		fmt.Fprintf(&b, "  %-13s %s\n      %s\n", c.name, c.summary, c.usage)
	}

	b.WriteString("\nreel <command> -h shows the flags of a command.\n")
	b.WriteString("exit codes: 0 ok, 1 cut.json is invalid, 2 bad command line, 3 the command failed\n")

	_, _ = io.WriteString(w, b.String())
}

// newFlagSet is the flag set of a command that prints its usage line and flags to output.
func newFlagSet(name, usage string, output io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(output)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: "+usage)
		fs.PrintDefaults()
	}

	return fs
}

// parseFlags parses args into fs; extra positional arguments are an error.
func parseFlags(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("failed to parse flags: %w: %w", errUsage, err)
	}

	if fs.NArg() > 0 {
		fs.Usage()

		return fmt.Errorf("failed to parse flags: %w: %w: %s", errUsage, errExtraArgs, strings.Join(fs.Args(), " "))
	}

	return nil
}

var errExtraArgs = errors.New("unexpected arguments")

// requireFlag fails with the usage when a required flag is empty.
func requireFlag(fs *flag.FlagSet, name, value string) error {
	if value != "" {
		return nil
	}

	fs.Usage()

	return fmt.Errorf("failed to parse flags: %w: %w: -%s", errUsage, errMissingFlag, name)
}

var errMissingFlag = errors.New("missing required flag")
