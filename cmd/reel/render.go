package main

import (
	"context"
	"fmt"
)

const renderName = "render"

// renderCommand: render cut.json exactly → reel.mp4, timeline.json (W1.2). Not implemented yet: W1.2 replaces runRender (and only this file).
func renderCommand() command {
	return command{
		name:    renderName,
		usage:   "reel render -cut CUT -out VDIR",
		summary: "render cut.json exactly → reel.mp4, timeline.json",
		run:     runRender,
	}
}

func runRender(context.Context, []string, *streams) error {
	return fmt.Errorf("%s: %w", renderName, errNotImplemented)
}
