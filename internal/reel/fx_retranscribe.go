package reel

import (
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// RetranscribeModule provides the Retranscriber of reel retranscribe; it needs transcription.Module (with
// ffmpeg.Module and whisper.Module).
var RetranscribeModule = fx.Module("reel-retranscribe",
	fx.Provide(asReelSpeech, fx.Private),
	fx.Provide(NewRetranscriber),
)

func asReelSpeech(s *transcription.Service) speechTranscriber {
	return s
}
