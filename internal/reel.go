package internal

import (
	"log/slog"

	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/logger"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/providers/whisper"
	"github.com/Prokud1n/ai-agents/internal/reel"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// The commands of cmd/reel (the editor workflow of W1) build their graphs here: one Declare…Options per command that
// needs services, each from reelOptions and only the modules it uses. Like transcribe they log to stderr and are used
// with fx.Populate without app.Start, so a long command is not limited by the fx start timeout.

// reelOptions are the stderr logger and the fx logger with the modules of a command; the config of the command must
// provide config.Logging.
func reelOptions(modules ...fx.Option) []fx.Option {
	return append([]fx.Option{
		fx.Provide(logger.NewStderr),
		fx.WithLogger(func(log *slog.Logger) fxevent.Logger {
			fxLogger := &fxevent.SlogLogger{Logger: log}
			fxLogger.UseLogLevel(slog.LevelDebug)

			return fxLogger
		}),
	}, modules...)
}

// DeclareReelTranscribeOptions builds reel transcribe: Whisper and ffmpeg, the transcribe config only (no database,
// storage or Telegram settings).
func DeclareReelTranscribeOptions() []fx.Option {
	return reelOptions(
		fx.Provide(config.ParseTranscribe),
		ffmpeg.Module,
		whisper.Module,
		transcription.Module,
		reel.PrepareModule,
	)
}
