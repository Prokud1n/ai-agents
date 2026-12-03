package main

import (
	"context"
	"fmt"
)

const framesName = "frames"

// framesCommand: contact sheets of the joints, texts and the whole reel → VDIR/frames/ (W1.3). Not implemented yet: W1.3 replaces runFrames (and only this file).
func framesCommand() command {
	return command{
		name:    framesName,
		usage:   "reel frames -dir VDIR [-at 12.5,30]",
		summary: "contact sheets of the joints, texts and the whole reel → VDIR/frames/",
		run:     runFrames,
	}
}

func runFrames(context.Context, []string, *streams) error {
	return fmt.Errorf("%s: %w", framesName, errNotImplemented)
}
