package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
	"go.uber.org/fx"
)

// Reel configures reel render (cmd/reel, W1.2): the texts of the top line of the trainer's style, the same variables
// as the app's (config.Editor), with her texts by default (an empty value takes the default too).
type Reel struct {
	TopbarLeft  string `env:"REELS_TOPBAR_LEFT"  envDefault:"tg: @ana_prokudina"`
	TopbarRight string `env:"REELS_TOPBAR_RIGHT" envDefault:"2x"`
}

// ReelRender is the config of reel render: ffmpeg, the subtitle fonts and the top line only.
type ReelRender struct {
	fx.Out

	Logging   Logging
	FFmpeg    *FFmpeg    `env:",init"`
	Subtitles *Subtitles `env:",init"`
	Reel      *Reel      `env:",init"`
}

func ParseReelRender() (ReelRender, error) {
	var cfg ReelRender

	if err := env.Parse(&cfg); err != nil {
		return ReelRender{}, fmt.Errorf("failed to parse reel render config: %w", err)
	}

	return cfg, nil
}
