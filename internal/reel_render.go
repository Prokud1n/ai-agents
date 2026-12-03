package internal

import (
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/reel"
	"github.com/Prokud1n/ai-agents/internal/subtitles"
)

// DeclareReelRenderOptions builds reel render: ffmpeg and the subtitles (fonts), the reel render config only (no
// Whisper, database, storage or Telegram settings).
func DeclareReelRenderOptions() []fx.Option {
	return reelOptions(
		fx.Provide(config.ParseReelRender),
		ffmpeg.Module,
		subtitles.Module,
		reel.RenderModule,
	)
}
