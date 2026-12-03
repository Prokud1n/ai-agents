package reel

import (
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// MeasureModule provides the Measurer of reel measure; it needs ffmpeg.Module.
var MeasureModule = fx.Module("reel-measure",
	fx.Provide(asReelMeter, fx.Private),
	fx.Provide(NewMeasurer),
)

func asReelMeter(r *ffmpeg.Runner) reelMeter {
	return r
}
