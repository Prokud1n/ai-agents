package roughcut

import (
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// testSettings are the thresholds the builder tests were written with (the margins before T3.19b): they check how
// the plan is built from the settings, not the defaults (TestDefaultMargins).
func testSettings() Settings {
	return Settings{MaxPause: 0.4, PadBefore: 0.08, PadAfter: 0.12}
}

// newSpeechLevels prepares the levels with the threshold of the rough cut (SpeechOptions zero).
func newSpeechLevels(l *ffmpeg.Levels) *speechLevels {
	return newSpeechLevelsWith(l, SpeechOptions{})
}
