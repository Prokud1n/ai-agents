package internal

import (
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/reel"
)

// DeclareReelFramesOptions builds reel frames: ffmpeg and the fonts directory of the subtitles config.
func DeclareReelFramesOptions() []fx.Option {
	return reelOptions(
		fx.Provide(config.ParseSubtitlesCommand),
		ffmpeg.Module,
		reel.FramesModule,
	)
}
