package main

import (
	"context"
	"fmt"
)

// retranscribeCommand: Whisper on reel.mp4 against the intended text → retranscribe.json (W1.3). Not implemented yet: W1.3 replaces runRetranscribe (and only this file).
func retranscribeCommand() command {
	return command{
		name:    "retranscribe",
		usage:   "reel retranscribe -dir VDIR",
		summary: "Whisper on reel.mp4 against the intended text → retranscribe.json",
		run:     runRetranscribe,
	}
}

func runRetranscribe(context.Context, []string, *streams) error {
	return fmt.Errorf("retranscribe: %w", errNotImplemented)
}
