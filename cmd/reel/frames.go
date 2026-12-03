package main

import (
	"context"
	"fmt"
)

// framesCommand: contact sheets of the joints, texts and the whole reel → VDIR/frames/ (W1.3). Not implemented yet: W1.3 replaces runFrames (and only this file).
func framesCommand() command {
	return command{
		name:    "frames",
		usage:   "reel frames -dir VDIR [-at 12.5,30]",
		summary: "contact sheets of the joints, texts and the whole reel → VDIR/frames/",
		run:     runFrames,
	}
}

func runFrames(context.Context, []string, *streams) error {
	return fmt.Errorf("frames: %w", errNotImplemented)
}
