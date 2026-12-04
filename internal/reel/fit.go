package reel

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Prokud1n/ai-agents/internal/subtitles"
)

// MaxTeaserDuration: a teaser longer than this by its words is longer than the style wants (the hook takes 2–3.5 s);
// reel validate warns (W2.3), it is not an error: the trainer may set the phrase.
const MaxTeaserDuration = 3.5

// WidthErrors are the lines of the hook and of the topic title too wide for the frame even at the smallest scale
// render draws them at (subtitles.FitExplicitLine, W2.3): libass never wraps them, so such a line would be drawn past
// the side margins — the agent breaks it into more lines. reel validate reports them as errors (*FieldError on
// opening.hook.lines[i] and titles[i].text), reel render only warns (a cut.json of before W2.3 is still rendered).
func WidthErrors(cut *Cut) []error {
	var errs []error

	check := func(field, prefix, line string, typewriter bool) {
		fit := subtitles.FitExplicitLine(line, typewriter)
		if fit.Fits() {
			return
		}

		errs = append(errs, &FieldError{Field: field, Message: fmt.Sprintf(
			"%sthe line is %.0f px wide at the smallest scale %d %%, wider than the %.0f px of the frame for it "+
				"(it fills them at %d %%): break it into more lines", prefix,
			fit.Width*float64(fit.MinScale)/percent, fit.MinScale, fit.Room, fit.Scale())})
	}

	if h := cut.Opening.Hook; h != nil {
		for i, line := range h.Lines {
			check("opening.hook.lines["+strconv.Itoa(i)+"]", "", line, h.Animation == TypewriterHookAnimation)
		}
	}

	for i, t := range cut.Titles {
		if t.Kind != TopicTitleKind {
			continue
		}

		lines := strings.Split(t.Text, LineBreak)
		for k, line := range lines {
			prefix := ""
			if len(lines) > 1 {
				prefix = "line " + strconv.Itoa(k+1) + ": "
			}

			check(indexField("titles", i)+".text", prefix, line, false)
		}
	}

	return errs
}

// Warnings are what reel validate reports about a cut without rejecting it (W2.3): a teaser longer than
// MaxTeaserDuration by its words. The spans with unknown ids are skipped (Validate reports them).
func Warnings(cut *Cut, t *Transcript) []string {
	var out []string

	if cut.Opening.Variant == TeaserOpeningVariant && cut.Opening.Teaser != nil {
		from, okFrom := t.WordIndex(cut.Opening.Teaser.From)
		to, okTo := t.WordIndex(cut.Opening.Teaser.To)

		if okFrom && okTo && from <= to {
			if length := t.SpanDuration(from, to); length > MaxTeaserDuration+timeEpsilon {
				out = append(out, fmt.Sprintf("opening.teaser: the teaser is %.1f s by its words, the style wants at "+
					"most %.1f s (fine if the trainer set the phrase)", length, MaxTeaserDuration))
			}
		}
	}

	return out
}
