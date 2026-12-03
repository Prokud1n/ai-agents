package main

import (
	"context"
	"fmt"
)

// measureCommand: measure reel.mp4 of the round → measure.json (W1.3). Not implemented yet: W1.3 replaces runMeasure (and only this file).
func measureCommand() command {
	return command{
		name:    "measure",
		usage:   "reel measure -dir VDIR",
		summary: "measure reel.mp4 of the round → measure.json",
		run:     runMeasure,
	}
}

func runMeasure(context.Context, []string, *streams) error {
	return fmt.Errorf("measure: %w", errNotImplemented)
}
