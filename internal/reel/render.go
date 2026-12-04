package reel

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/editjob"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/roughcut"
	"github.com/Prokud1n/ai-agents/internal/subtitles"
)

// The sound and the colour of reel render: the mechanics, the same for every cut.
const (
	// RenderLoudness is the loudness of the reel, LUFS (the trainer's reels are about -15).
	RenderLoudness = -15.0
	// renderTruePeak the limiter keeps the peaks at; the encoded file is brought under -1 dBTP (ffmpeg.capFilePeak).
	renderTruePeak = -2.0
	// renderLoudnessRange the one-pass loudnorm leaves (a transcript without the measured loudness).
	renderLoudnessRange = 11.0
	// quietestSource: a source quieter than this (LUFS) is noise: its level is kept.
	quietestSource = -50.0
	// renderWarmth of the chroma, as the trainer's style (±2); the exposure curve and the shadow of the top are fitted
	// to the luma of the source (fitGrade, W2.2).
	renderWarmth = 2
)

var (
	// ErrNoSourceStream: the source has no sound or no picture.
	ErrNoSourceStream = errors.New("the source needs a video and an audio stream")
	// ErrNoFrameRate: the frame rate of the source is unknown.
	ErrNoFrameRate = errors.New("the frame rate of the source is unknown")
)

// InvalidCutError is a cut.json that does not pass Validate: Errors are all its errors (*FieldError).
type InvalidCutError struct {
	Errors []error
}

func (e *InvalidCutError) Error() string {
	return fmt.Sprintf("cut.json is invalid: %d errors", len(e.Errors))
}

type sourceProber interface {
	Probe(ctx context.Context, path string) (ffmpeg.MediaInfo, error)
	MeanLuma(ctx context.Context, path string, moments []float64, toneMap bool, zoom float64) (ffmpeg.Luma, error)
}

type explicitBurner interface {
	BurnExplicit(ctx context.Context, data *subtitles.ExplicitData) (*subtitles.BurnResult, error)
}

// Renderer makes the reel of a cut exactly (reel render): the parts of the source by the sound, the texts and the
// framing as cut.json says, the colour and the loudness of the render.
type Renderer struct {
	media  sourceProber
	burner explicitBurner
	topbar *config.Reel
	// styleFile is SUBTITLES_STYLE_FILE: render draws the trainer's style whatever it says (a warning).
	styleFile string
	log       *slog.Logger
}

func NewRenderer(
	media sourceProber,
	burner explicitBurner,
	topbar *config.Reel,
	subs *config.Subtitles,
	log *slog.Logger,
) *Renderer {
	return &Renderer{media: media, burner: burner, topbar: topbar, styleFile: subs.StyleFile, log: log}
}

// sourceFiles are the files of the source directory a render reads; luma is of source.json (nil — none there).
type sourceFiles struct {
	transcript *Transcript
	levels     *Levels
	source     string
	luma       *Luma
}

// Render renders data.Cut into data.Out (the round directory; its parent is the source directory): reel.mp4 (through a
// temporary file in it) and timeline.json. An invalid cut is *InvalidCutError, before anything is rendered.
func (r *Renderer) Render(ctx context.Context, data *RenderData) (*RenderResult, error) {
	if data.Cut == "" || data.Out == "" {
		return nil, fmt.Errorf("failed to render: %w", ErrEmptyArgument)
	}

	files, err := readSourceDir(filepath.Dir(filepath.Clean(data.Out)))
	if err != nil {
		return nil, err
	}

	cut, err := LoadCut(data.Cut)

	// A file that cannot be read is a failure of the run (exit code 3), one that cannot be parsed an invalid cut.
	var pathErr *fs.PathError

	switch {
	case errors.As(err, &pathErr):
		return nil, err
	case err != nil:
		return nil, &InvalidCutError{Errors: []error{err}}
	}

	if errs := Validate(cut, files.transcript); len(errs) > 0 {
		return nil, &InvalidCutError{Errors: errs}
	}

	info, err := r.media.Probe(ctx, files.source)
	if err != nil {
		return nil, fmt.Errorf("failed to probe the source: %w", err)
	}

	rate := roughcut.TargetFrameRate(&info)

	switch {
	case !info.HasAudio || !info.HasVideo:
		return nil, fmt.Errorf("failed to render %s: %w", files.source, ErrNoSourceStream)
	case rate.Float() <= 0:
		return nil, fmt.Errorf("failed to render %s: %w", files.source, ErrNoFrameRate)
	}

	plan, err := planReel(cut, files, roughcut.SourceDuration(&info), rate.Float())
	if err != nil {
		return nil, err
	}

	r.warn(ctx, cut, plan)
	r.warnInputs(ctx, plan, &info, rate)

	zoomShare, zoom := framingZoom(plan.framing)
	light := lightOf(r.sourceLuma(ctx, files, &info, zoom), info.DisplayAspect())
	grade := fitGrade(light, zoomShare)
	r.log.InfoContext(ctx, "reel: the colour of the frame", "colour", gradeNote(grade, light, zoomShare))

	if err := prepareOut(data.Out); err != nil {
		return nil, err
	}

	return r.render(ctx, &renderJob{
		cut: cut, files: files, info: &info, rate: rate, plan: plan, out: data.Out, grade: grade,
	})
}

// sourceLuma is the luma of the source: of source.json when no piece is shown closer, measured otherwise (with the
// window of the zoom: source.json has the frame only) or when source.json has none; nil when it is not known (the grade
// is the preset then, logged).
func (r *Renderer) sourceLuma(
	ctx context.Context,
	files *sourceFiles,
	info *ffmpeg.MediaInfo,
	zoom float64,
) *ffmpeg.Luma {
	var stored *ffmpeg.Luma
	if l := files.luma; l != nil {
		stored = &ffmpeg.Luma{Mean: l.Mean, Top: l.Top, Bottom: l.Bottom}
	}

	if stored != nil && zoom <= noZoom {
		return stored
	}

	luma, err := measureLuma(ctx, r.media, files.source, info, zoom)
	if err != nil {
		r.log.WarnContext(ctx, "reel: failed to measure the luma of the source, the colour of the frame by source.json "+
			"or the preset", "error", err)

		return stored
	}

	return luma
}

// prepareOut creates the round directory and removes timeline.json of an earlier render: it must not stay next to a
// reel it was not made with (it is written after the reel, so a failed render leaves none).
func prepareOut(dir string) error {
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return fmt.Errorf("failed to create %s: %w", dir, err)
	}

	if err := os.Remove(filepath.Join(dir, TimelineFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to remove the old %s: %w", TimelineFile, err)
	}

	return nil
}

// readSourceDir reads transcript.json and levels.json and finds the source.
func readSourceDir(dir string) (*sourceFiles, error) {
	transcript, err := Load[Transcript](filepath.Join(dir, TranscriptFile))
	if err != nil {
		return nil, err
	}

	levels, err := Load[Levels](filepath.Join(dir, LevelsFile))
	if err != nil {
		return nil, err
	}

	source, err := FindSource(dir)
	if err != nil {
		return nil, err
	}

	files := &sourceFiles{transcript: transcript, levels: levels, source: source}

	// source.json is optional: without it (or its luma) render measures the luma itself.
	info, err := Load[Source](filepath.Join(dir, SourceFile))

	switch {
	case err == nil:
		files.luma = info.Luma
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}

	return files, nil
}

// reelPlan is the reel of a cut before the render: its layout and the times of its texts.
type reelPlan struct {
	layout    *reelLayout
	subtitles []TimelineSubtitle
	titles    []TimelineTitle
	hook      *TimelineHook
	hookZoom  hookZoom
	framing   []ffmpeg.FrameSpan
	// reveals are the moments the words of every subtitle become opaque (subtitle_reveal words; nil — phrase);
	// uneven are the subtitles whose words did not match the words of the text (revealTimes).
	reveals [][]float64
	uneven  []int
	// quiet are the words of the reel heard near the threshold of speech (quietWords).
	quiet []string
}

// planReel lays the cut out and times its texts.
func planReel(cut *Cut, files *sourceFiles, duration, rate float64) (*reelPlan, error) {
	layout, err := buildLayout(&layoutData{
		cut: cut, transcript: files.transcript, levels: files.levels.FFmpeg(), duration: duration, rate: rate,
	})
	if err != nil {
		return nil, err
	}

	hook := hookTime(cut, files.transcript, layout, rate)
	// The close-up of the hook keeps its time; its text may end earlier, clear of a subtitle (clearTexts).
	hz := hookZoomOf(layout.parts, hook, cut.Opening.Hook.Zoom)
	shown, titles, subs := clearTexts(hook, titleTimes(cut, files.transcript, layout, hook.ReelEnd),
		subtitleTimes(cut, files.transcript, layout, nil))

	plan := &reelPlan{
		layout:    layout,
		subtitles: subs,
		titles:    titles,
		hook:      shown,
		hookZoom:  hz,
		framing:   framingSpans(layout.parts, hz),
	}

	if cut.SubtitleReveal.ByWords() {
		for i, heard := range subtitleHeard(cut, files.transcript, layout) {
			times, uneven := revealTimes(cut.Subtitles[i].Text, heard)
			plan.reveals = append(plan.reveals, times)

			if uneven {
				plan.uneven = append(plan.uneven, i)
			}
		}
	}

	plan.quiet = quietWords(files.levels, files.transcript, layout.words)

	return plan, nil
}

// renderJob is one render.
type renderJob struct {
	cut   *Cut
	files *sourceFiles
	info  *ffmpeg.MediaInfo
	rate  ffmpeg.Rational
	plan  *reelPlan
	out   string
	grade *ffmpeg.Grade
}

// render burns the reel and writes timeline.json.
func (r *Renderer) render(ctx context.Context, job *renderJob) (*RenderResult, error) {
	burned, err := r.burner.BurnExplicit(ctx, explicitData(job, r.topbar))
	if err != nil {
		return nil, fmt.Errorf("failed to render the reel: %w", err)
	}

	l := job.plan.layout
	timeline := &Timeline{
		Duration: roundTime(l.duration), FPS: job.rate.String(), Parts: l.parts, Joints: l.joints, Words: l.words,
		Subtitles: job.plan.subtitles, Titles: job.plan.titles, Hook: job.plan.hook,
	}

	if burned.Sound != nil && burned.Sound.Output != nil {
		timeline.Loudness = &TimelineLoudness{
			Integrated: burned.Sound.Output.Integrated, TruePeak: burned.Sound.Output.TruePeak,
		}
	}

	if burned.Sound != nil && burned.Sound.FitError != nil {
		r.log.WarnContext(ctx, "reel: the loudness was not fitted to the cut", "error", burned.Sound.FitError)
	}

	path := filepath.Join(job.out, TimelineFile)
	if err := Save(path, timeline); err != nil {
		return nil, err
	}

	r.log.InfoContext(ctx, "reel: rendered", "duration", timeline.Duration, "parts", len(l.parts),
		"joints", len(l.joints), "subtitles", len(timeline.Subtitles), "titles", len(timeline.Titles))

	return &RenderResult{
		Timeline: timeline, Files: []string{filepath.Join(job.out, ReelFile), path},
		FontFallbacks: burned.FontFallbacks,
	}, nil
}

// explicitData is what the subtitles render draws: the cut of the source with its framing, colour and sound, and the
// texts at their times.
func explicitData(job *renderJob, topbar *config.Reel) *subtitles.ExplicitData {
	p := job.plan
	opts := ffmpeg.RenderOptions{
		Fade: roughcut.JunctionFade, FrameRate: job.rate, Offset: roughcut.AudioOffset(job.info), Source: job.info.Frame(),
		Denoise: &ffmpeg.Denoise{NoiseFloor: ffmpeg.NoiseFloorFor(job.files.transcript.Loudness)},
	}

	if measured := job.files.transcript.Loudness; measured == nil || measured.Integrated >= quietestSource {
		opts.Loudness = &ffmpeg.LoudnessTarget{
			Integrated: RenderLoudness, TruePeak: renderTruePeak, Range: renderLoudnessRange, Measured: measured,
		}
	}

	data := &subtitles.ExplicitData{
		VideoPath: job.files.source, OutputPath: filepath.Join(job.out, ReelFile),
		Cut: &ffmpeg.Cut{
			Segments: p.layout.segments, Options: opts, Grade: job.grade, Framing: p.framing,
		},
		ToneMap: job.info.HDR(), Duration: p.layout.duration,
		FadeEvery:  job.cut.SubtitleReveal.ByWords(),
		TopbarLeft: topbar.TopbarLeft, TopbarRight: topbar.TopbarRight,
		MinOverlap: UnderHookMinOverlap,
	}

	// A hook without lines draws nothing: the speech under it has its subtitles at their place.
	if len(p.hook.Lines) > 0 {
		data.Hook = &subtitles.ExplicitHook{
			Lines: p.hook.Lines, Start: p.hook.ReelStart, End: p.hook.ReelEnd,
			Select:     job.cut.Opening.Hook.Animation == SelectBoxHookAnimation,
			Typewriter: job.cut.Opening.Hook.Animation == TypewriterHookAnimation,
			SpeedLines: job.cut.Opening.Hook.SpeedLines,
		}
	}

	if job.cut.Opening.Variant == TeaserOpeningVariant && p.layout.mainStart > 0 {
		data.Camera = &subtitles.ExplicitSpan{Start: 0, End: p.layout.mainStart}
	}

	for i, s := range p.subtitles {
		sub := subtitles.ExplicitSubtitle{Text: s.Text, Start: s.ReelStart, End: s.ReelEnd}
		if i < len(p.reveals) {
			sub.Reveal = p.reveals[i]
		}

		data.Subtitles = append(data.Subtitles, sub)
	}

	for i, t := range p.titles {
		data.Titles = append(data.Titles, subtitles.ExplicitTitle{
			Text: t.Text, Start: t.ReelStart, End: t.ReelEnd, Below: job.cut.Titles[i].Place == BelowTitlePlace,
			Topic: t.Kind == TopicTitleKind,
		})
	}

	return data
}

// warn logs what the render changed of the decision (a title under the hook, the zoom of the hook in the middle of
// the speech, the words of a subtitle revealed evenly) and what of the configuration it does not use.
func (r *Renderer) warn(ctx context.Context, cut *Cut, p *reelPlan) {
	h := cut.Opening.Hook

	for _, i := range p.uneven {
		r.log.WarnContext(ctx, "reel: the words of a subtitle text do not match its words, they are revealed evenly",
			"index", i, "text_words", len(subtitles.RevealWords(cut.Subtitles[i].Text)),
			"text", strings.ReplaceAll(cut.Subtitles[i].Text, LineBreak, " "))
	}

	if len(p.quiet) > 0 {
		r.log.WarnContext(ctx, "reel: words of the reel are heard near the threshold of speech, their quiet parts may "+
			"be cut", "words", len(p.quiet), "ids", strings.Join(p.quiet, ","), "near_db", NearThreshold)
	}

	if p.hookZoom.midPhrase {
		r.log.WarnContext(ctx, "reel: the zoom of the hook changes in the middle of the speech: no joint near the end "+
			"of the hook", "hook_end", p.hook.ReelEnd, "hook_zoom", h.Zoom)
	}

	for _, t := range p.titles {
		if t.ReelEnd <= t.ReelStart {
			r.log.WarnContext(ctx, "reel: a title ends before the hook does and is not shown", "index", t.Index)
		}
	}

	// reel validate rejects such a line (W2.3); a cut of before it is still rendered, the line past the margins.
	for _, err := range WidthErrors(cut) {
		r.log.WarnContext(ctx, "reel: a line of the hook or the topic is wider than the frame, libass draws it past "+
			"the side margins", "error", err)
	}

	r.warnConfig(ctx)
}

// warnConfig logs a top line that is not drawn and the style file render does not read.
func (r *Renderer) warnConfig(ctx context.Context) {
	if r.styleFile != "" {
		r.log.WarnContext(ctx, "reel: SUBTITLES_STYLE_FILE is ignored, render draws the trainer's style",
			"file", r.styleFile)
	}

	if !subtitles.DefaultStyle().Topbar.Enabled {
		r.log.WarnContext(ctx, "reel: the style has no top line")

		return
	}

	// A slice, not a map: the warnings come in the same order on every run.
	for _, side := range []struct{ name, text string }{
		{name: "REELS_TOPBAR_LEFT", text: r.topbar.TopbarLeft},
		{name: "REELS_TOPBAR_RIGHT", text: r.topbar.TopbarRight},
	} {
		if err := editjob.CheckTopbar(side.text); err != nil {
			r.log.WarnContext(ctx, "reel: a text of the top line is invalid and not drawn", "variable", side.name,
				"error", err)
		}
	}
}

// warnInputs logs a cut that decodes more inputs than the memory budget holds (segments that go back in the source
// get inputs of their own).
func (r *Renderer) warnInputs(ctx context.Context, p *reelPlan, info *ffmpeg.MediaInfo, rate ffmpeg.Rational) {
	inputs, limit := ffmpeg.CutInputs(p.layout.segments, ffmpeg.RenderOptions{
		FrameRate: rate, Offset: roughcut.AudioOffset(info), Source: info.Frame(),
	})
	if inputs > limit {
		r.log.WarnContext(ctx, "reel: more inputs than the memory budget of the decoders holds", "inputs", inputs,
			"limit", limit, "width", info.Width, "height", info.Height, "pixel_format", info.PixelFormat)
	}
}
