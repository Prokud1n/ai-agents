package internal

import (
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/reel"
)

// DeclareReelMeasureOptions builds reel measure: ffmpeg only (no Whisper, database or Telegram settings).
func DeclareReelMeasureOptions() []fx.Option {
	return reelOptions(
		fx.Provide(config.ParseSubtitlesCommand),
		ffmpeg.Module,
		reel.MeasureModule,
	)
}
