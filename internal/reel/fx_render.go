package reel

import (
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/subtitles"
)

// RenderModule provides the Renderer of reel render; it needs ffmpeg.Module, subtitles.Module and *config.Reel.
var RenderModule = fx.Module("reel-render",
	fx.Provide(asSourceProber, asExplicitBurner, fx.Private),
	fx.Provide(NewRenderer),
)

func asSourceProber(r *ffmpeg.Runner) sourceProber {
	return r
}

func asExplicitBurner(s *subtitles.Service) explicitBurner {
	return s
}
