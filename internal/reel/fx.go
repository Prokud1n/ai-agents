package reel

import (
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// PrepareModule provides the Preparer of reel transcribe; it needs ffmpeg.Module and transcription.Module. The other
// commands add their own modules next to it, so a command builds only what it uses.
var PrepareModule = fx.Module("reel-prepare",
	fx.Provide(asSpeechTranscriber, asMediaAnalyzer, fx.Private),
	fx.Provide(NewPreparer),
)

func asSpeechTranscriber(s *transcription.Service) speechTranscriber {
	return s
}

func asMediaAnalyzer(r *ffmpeg.Runner) mediaAnalyzer {
	return r
}
