package main

import (
	"context"
	"fmt"
	"io"

	"github.com/Prokud1n/ai-agents/internal"
	"github.com/Prokud1n/ai-agents/internal/reel"
)

const (
	retranscribeName  = "retranscribe"
	retranscribeUsage = "reel retranscribe -dir VDIR"
)

// retranscribeCommand transcribes reel.mp4 of a round again and compares it with the intended text →
// VDIR/retranscribe.json. It needs ffmpeg in PATH and OPENAI_API_KEY.
func retranscribeCommand() command {
	return command{
		name:    retranscribeName,
		usage:   retranscribeUsage,
		summary: "Whisper on reel.mp4 against the intended text → retranscribe.json",
		run:     runRetranscribe,
	}
}

func runRetranscribe(ctx context.Context, args []string, out *streams) error {
	dir, err := parseDirFlag(retranscribeName, retranscribeUsage, args, out.stderr)
	if err != nil {
		return err
	}

	retranscriber, err := build[*reel.Retranscriber](internal.DeclareReelRetranscribeOptions())
	if err != nil {
		return err
	}

	result, err := retranscriber.Retranscribe(ctx, dir)
	if err != nil {
		return err
	}

	r := result.Retranscribe
	summary := fmt.Sprintf("%s\nсовпадение %.1f%%, различий: %d (у стыков: %d)\n",
		result.Path, r.Match*percent, len(r.Diffs), nearJoints(r.Diffs))

	if _, err := io.WriteString(out.stdout, summary); err != nil {
		return fmt.Errorf("failed to write summary: %w", err)
	}

	return nil
}

const percent = 100

func nearJoints(diffs []reel.RetranscribeDiff) int {
	n := 0

	for _, d := range diffs {
		if d.NearJoint != nil {
			n++
		}
	}

	return n
}
