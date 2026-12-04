package subtitles

import (
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// Branding is the top line over the whole reel («tg: @ana_prokudina» on the left, «2x» on the right), drawn when the
// style has it (topbar.enabled); a text that fails CheckTopbar is not drawn.
type Branding struct {
	TopbarLeft  string
	TopbarRight string
}

type BurnResult struct {
	Cues int
	// FontFallbacks lists style fonts libass did not find and replaced ("Manrope -> /usr/share/.../Inter-Bold.otf"):
	// the video is rendered, but not in the brand fonts.
	FontFallbacks []string
	// MissingGlyphs are libass reports of characters absent in the fonts (e.g. emoji in the transcript).
	MissingGlyphs []string
	// Fonts are the fonts libass selected for the style families.
	Fonts []ffmpeg.FontSelection
	// Sound is what the render did to the loudness of a cut (the gain, its correction, the measured result); nil
	// without a cut or a loudness target.
	Sound *ffmpeg.SoundReport
}
