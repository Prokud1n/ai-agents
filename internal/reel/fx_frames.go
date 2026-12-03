package reel

import (
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// FramesModule provides the Framer of reel frames; it needs ffmpeg.Module and *config.Subtitles (the fonts).
var FramesModule = fx.Module("reel-frames",
	fx.Provide(asFrameGrabber, fx.Private),
	fx.Provide(NewFramer),
)

func asFrameGrabber(r *ffmpeg.Runner) frameGrabber {
	return r
}
