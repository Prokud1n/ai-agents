package subtitles

const (
	sectionStyleName = "Section"
)

// SectionStyle is the look and the place of the section headings of a talking head («СТРАХ 1», «СТРАХ 2»): one line
// centered above the subtitles, shown from the start of a section until the end of its first phrase (the question or
// the thesis; the phrase that reads the heading out is skipped, and its words are not shown in the subtitles),
// MinDuration..MaxDuration seconds; the next heading replaces it. Disabled: the headings are drawn as callouts of the
// screen notes, in the hook's style at its place.
type SectionStyle struct {
	TextStyle

	// Margin is the top of the line from the top of the frame (the line is as tall as the font size).
	Margin int
	// Fade in and out, in milliseconds.
	Fade int
}

// defaultSection is the look of the trainer's headings: peach Fira Sans Extra Condensed ExtraBold capitals, the
// 47 px capitals of her «СТРАХ 1» centered at 410 px. Off outside the trainer's style.
func defaultSection() SectionStyle {
	return SectionStyle{
		TextStyle: TextStyle{Font: defaultAccentFont, Size: 78, Color: peach},
		Margin:    372,
		Fade:      150,
	}
}

// sectionLineChars is how many characters of a heading fit between the hook's side margins unsqueezed.
func (s *Style) sectionLineChars() int {
	width := float64(FrameWidth - 2*s.hookMarginSide())

	return max(int(width/(float64(s.Section.Size)*s.Hook.CharWidth)), 1)
}

// sectionStyleLine is the style of the headings: centered at the top at section.margin within the hook's side margins,
// with the outline of the subtitles and the shadow of the hook.
func sectionStyleLine(style *Style) string {
	spec := styleSpec{
		name: sectionStyleName, text: &style.Section.TextStyle, outline: style.Outline.Color,
		back: style.Hook.Shadow.Color, borderStyle: outlineBorderStyle, outlineSize: style.Outline.Size,
		shadow: style.Hook.Shadow.Size, alignment: topAlignment, marginL: style.hookMarginSide(),
		marginR: style.hookMarginSide(), marginV: style.Section.Margin,
	}

	return spec.line()
}
