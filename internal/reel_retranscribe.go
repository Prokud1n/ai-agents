package internal

import (
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/providers/whisper"
	"github.com/Prokud1n/ai-agents/internal/reel"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// DeclareReelRetranscribeOptions builds reel retranscribe: Whisper and ffmpeg, the transcribe config only.
func DeclareReelRetranscribeOptions() []fx.Option {
	return reelOptions(
		fx.Provide(config.ParseTranscribe),
		ffmpeg.Module,
		whisper.Module,
		transcription.Module,
		reel.RetranscribeModule,
	)
}
