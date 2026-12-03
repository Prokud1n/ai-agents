package main

import (
	"context"
	"fmt"
)

const measureName = "measure"

// measureCommand: measure reel.mp4 of the round → measure.json (W1.3). Not implemented yet: W1.3 replaces runMeasure (and only this file).
func measureCommand() command {
	return command{
		name:    measureName,
		usage:   "reel measure -dir VDIR",
		summary: "measure reel.mp4 of the round → measure.json",
		run:     runMeasure,
	}
}

func runMeasure(context.Context, []string, *streams) error {
	return fmt.Errorf("%s: %w", measureName, errNotImplemented)
}
