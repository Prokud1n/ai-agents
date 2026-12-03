package reel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Prokud1n/ai-agents/internal/config"
	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// The sheets of a round (reel frames, W1.3) in VDIR/frames/, and of the source in DIR/look/.
const (
	JointsSheet   = "joints"
	TextSheet     = "text"
	OverviewSheet = "overview"
	ExtraSheet    = "extra"
	// LookDir is where the sheets of the source go (the directory of the run has no timeline.json).
	LookDir     = "look"
	sheetSuffix = ".png"
	// MaxSheetFrames on one sheet (2 rows of 6: a sheet the agent reads at a glance); more go to the pages
	// <kind>-2.png, <kind>-3.png …, the joints by 6 pairs.
	MaxSheetFrames = 12
	pageSeparator  = "-"
	// TextDelay (s): the frames of the texts are taken this long after a text appears (its animation is under way).
	TextDelay = 0.2
	// OverviewStep (s) between the frames of the overview.
	OverviewStep = 4.0
	// captionFont draws the captions (assets/fonts, SUBTITLES_FONTS_DIR).
	captionFont    = "Manrope-Medium.ttf"
	drawtextFilter = "drawtext"
	// defaultFrameRate if the video does not tell its own.
	defaultFrameRate = 30.0
	floatBits        = 64
	secondsUnit      = " s"
)

var (
	// ErrNoMoments: the source has no timeline; its frames are only the moments of -at.
	ErrNoMoments = errors.New("the directory has no timeline.json: frames of the source need -at moments")
	// ErrNoFrames: no frame of a sheet could be taken.
	ErrNoFrames = errors.New("no frame could be taken")
)

type frameGrabber interface {
	Probe(ctx context.Context, path string) (ffmpeg.MediaInfo, error)
	Frame(ctx context.Context, data *ffmpeg.FrameData) ([]byte, error)
	HasFilter(ctx context.Context, name string) (bool, error)
}

// Framer makes the contact sheets of a round or of the source (reel frames).
type Framer struct {
	media    frameGrabber
	fontsDir string
	log      *slog.Logger
}

func NewFramer(media frameGrabber, cfg *config.Subtitles, log *slog.Logger) *Framer {
	return &Framer{media: media, fontsDir: cfg.FontsDir, log: log}
}

// FramesData is the input of Framer.Frames.
type FramesData struct {
	// Dir is a round directory (with timeline.json and reel.mp4) or the directory of the run (with src.*).
	Dir string
	// At are extra moments, seconds of the reel (a round) or of the source.
	At []float64
}

// FramesResult is what Framer.Frames made.
type FramesResult struct {
	Sheets []string
	// Warnings are for the person: the captions are missing, a frame could not be taken.
	Warnings []string
}

// shot is a frame of a sheet: the moment and its caption.
type shot struct {
	at      float64
	caption string
}

// sheet is a sheet to make: its file and frames; stale are the pages of an earlier run past the new ones (removed).
type sheet struct {
	path  string
	shots []shot
	stale []string
}

// video is the file the frames are taken from and how.
type video struct {
	path      string
	duration  float64
	frameRate float64
	toneMap   bool
	fit       ffmpeg.FitMode
}

// Frames makes the sheets of data.Dir: of the round if it has timeline.json, else of the source (only data.At).
func (f *Framer) Frames(ctx context.Context, data *FramesData) (*FramesResult, error) {
	sheets, v, err := f.plan(ctx, data)
	if err != nil {
		return nil, err
	}

	result := &FramesResult{}
	font := f.captionFont(ctx, result)

	for _, s := range sheets {
		if len(s.shots) == 0 {
			continue
		}

		if err := os.MkdirAll(filepath.Dir(s.path), DirMode); err != nil {
			return nil, fmt.Errorf("failed to create %s: %w", filepath.Dir(s.path), err)
		}

		if err := f.makeSheet(ctx, v, &s, font, result); err != nil {
			return nil, err
		}

		for _, old := range s.stale {
			if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("failed to remove the old sheet %s: %w", filepath.Base(old), err)
			}
		}

		result.Sheets = append(result.Sheets, s.path)
	}

	return result, nil
}

// plan is the sheets of the directory and the video they come from.
func (f *Framer) plan(ctx context.Context, data *FramesData) ([]sheet, *video, error) {
	timeline, err := Load[Timeline](filepath.Join(data.Dir, TimelineFile))
	if err == nil {
		v, err := f.probe(ctx, filepath.Join(data.Dir, ReelFile))
		if err != nil {
			return nil, nil, err
		}

		dir := filepath.Join(data.Dir, FramesDir)
		if len(data.At) > 0 && sheetsMade(dir) {
			// the agent asks for a few moments of a round already looked at: only the extra sheets
			return pages(dir, ExtraSheet, momentShots(data.At, "")), v, nil
		}

		return roundSheets(dir, timeline, v.duration, v.frameRate, data.At), v, nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}

	src, err := FindSource(data.Dir)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to find timeline.json or the source in %s: %w", data.Dir, err)
	}

	if len(data.At) == 0 {
		return nil, nil, ErrNoMoments
	}

	v, err := f.probe(ctx, src)
	if err != nil {
		return nil, nil, err
	}

	return sourceSheets(data.Dir, data.At), v, nil
}

// probe reads the video the frames come from; a picture not 9:16 is padded, as the render does by default.
func (f *Framer) probe(ctx context.Context, path string) (*video, error) {
	info, err := f.media.Probe(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("failed to probe %s: %w", filepath.Base(path), err)
	}

	rate := info.AvgFrameRate.Float()
	if rate <= 0 {
		rate = info.RealFrameRate.Float()
	}

	if rate <= 0 {
		rate = defaultFrameRate
	}

	return &video{path: path, duration: info.Duration, frameRate: rate, toneMap: info.HDR(), fit: ffmpeg.PadFitMode}, nil
}

// captionFont is the font name of the captions; empty (with a warning) without drawtext or the font.
func (f *Framer) captionFont(ctx context.Context, result *FramesResult) string {
	if _, err := os.Stat(filepath.Join(f.fontsDir, captionFont)); err != nil {
		f.warn(ctx, result, "no font "+filepath.Join(f.fontsDir, captionFont)+": the frames go without captions")

		return ""
	}

	ok, err := f.media.HasFilter(ctx, drawtextFilter)
	if err != nil || !ok {
		f.warn(ctx, result, "ffmpeg has no drawtext filter (libfreetype): the frames go without captions")

		return ""
	}

	return captionFont
}

func (f *Framer) warn(ctx context.Context, result *FramesResult, text string) {
	result.Warnings = append(result.Warnings, text)
	f.log.WarnContext(ctx, "reel: "+text)
}

// makeSheet takes the frames of the sheet and writes it; a frame that cannot be taken is a gray cell with a warning,
// a moment past the end of the video is its last frame, captioned with its own time.
func (f *Framer) makeSheet(ctx context.Context, v *video, s *sheet, font string, result *FramesResult) error {
	frames := make([][]byte, 0, len(s.shots))
	taken := 0

	for _, sh := range s.shots {
		at, caption := clampMoment(sh.at, v.duration, v.frameRate), sh.caption
		if math.Abs(at-sh.at) > 1/v.frameRate+epsilon {
			caption = formatSeconds(at) + secondsUnit + " end"
			f.warn(ctx, result, "the moment "+formatSeconds(sh.at)+" s is past the end of the video: its last frame "+
				formatSeconds(at)+" s")
		}

		frame, err := f.media.Frame(ctx, &ffmpeg.FrameData{
			Path: v.path, At: at, Width: FrameWidth, Height: FrameHeight, Fit: v.fit, ToneMap: v.toneMap,
			Caption: caption, FontDir: f.fontsDir, FontName: font, FrameRate: v.frameRate,
		})
		if ctx.Err() != nil {
			return fmt.Errorf("failed to take the frames: %w", ctx.Err())
		}

		if err != nil {
			f.warn(ctx, result, noFramePrefix+formatSeconds(at)+" s: "+err.Error())
		} else {
			taken++
		}

		frames = append(frames, frame)
	}

	if taken == 0 {
		return fmt.Errorf("failed to make %s: %w", filepath.Base(s.path), ErrNoFrames)
	}

	return savePNG(s.path, composeSheet(frames, layoutSheet(len(frames))))
}

// noFramePrefix starts the warning of a frame that could not be taken.
const noFramePrefix = "no frame at "

// clampMoment keeps a moment inside the video: not past its last frame.
func clampMoment(at, duration, frameRate float64) float64 {
	if duration <= 0 {
		return max(at, 0)
	}

	return min(max(at, 0), max(duration-1/frameRate, 0))
}

// roundSheets are the sheets of a round in dir (VDIR/frames): the joints (the frame before and the frame at each),
// the texts, the overview and, with at, the extra moments; each by MaxSheetFrames a page.
func roundSheets(dir string, t *Timeline, duration, frameRate float64, at []float64) []sheet {
	if duration <= 0 {
		duration = t.Duration
	}

	sheets := pages(dir, JointsSheet, jointShots(t.Joints, frameRate))
	sheets = append(sheets, pages(dir, TextSheet, textShots(t))...)
	sheets = append(sheets, pages(dir, OverviewSheet, overviewShots(duration))...)

	if len(at) > 0 {
		sheets = append(sheets, pages(dir, ExtraSheet, momentShots(at, ""))...)
	}

	return sheets
}

// sheetsMade: the sheets of the round are there (overview.png, made for every reel).
func sheetsMade(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, OverviewSheet+sheetSuffix))

	return err == nil
}

// sourceSheets are the sheets of the moments of the source: DIR/look/frames-<first moment>.png (and its pages).
func sourceSheets(dir string, at []float64) []sheet {
	name := "frames-" + strconv.FormatFloat(at[0], 'f', -1, floatBits)

	return pages(filepath.Join(dir, LookDir), name, momentShots(at, "src "))
}

// pages split the shots into sheets of MaxSheetFrames: <name>.png, <name>-2.png, <name>-3.png …
func pages(dir, name string, shots []shot) []sheet {
	n := (len(shots) + MaxSheetFrames - 1) / MaxSheetFrames
	out := make([]sheet, 0, n)

	for p := range n {
		file := name + sheetSuffix
		if p > 0 {
			file = name + pageSeparator + strconv.Itoa(p+1) + sheetSuffix
		}

		out = append(out, sheet{
			path:  filepath.Join(dir, file),
			shots: shots[p*MaxSheetFrames : min((p+1)*MaxSheetFrames, len(shots))],
		})
	}

	if n > 0 {
		out[n-1].stale = stalePages(dir, name, n)
	}

	return out
}

// stalePages are the pages <name>-K.png in dir with K over n: left by an earlier run with more frames.
func stalePages(dir, name string, n int) []string {
	matches, err := filepath.Glob(filepath.Join(dir, name+pageSeparator+"*"+sheetSuffix))
	if err != nil {
		return nil
	}

	var stale []string

	for _, m := range matches {
		number := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(m), name+pageSeparator), sheetSuffix)
		if k, err := strconv.Atoi(number); err == nil && k > n {
			stale = append(stale, m)
		}
	}

	return stale
}

// jointShots pair the frame before each joint (one frame earlier) with the first frame after it (at the joint).
func jointShots(joints []TimelineJoint, frameRate float64) []shot {
	if frameRate <= 0 {
		frameRate = defaultFrameRate
	}

	shots := make([]shot, 0, 2*len(joints))

	for _, j := range joints {
		label := formatSeconds(j.ReelTime) + secondsUnit + " " + string(j.Kind)
		if SameSource(j) {
			label += " zoom" // no splice: the zoom changes
		}
		shots = append(shots,
			shot{at: j.ReelTime - 1/frameRate, caption: label + " before"},
			shot{at: j.ReelTime, caption: label + " after"},
		)
	}

	return shots
}

// textShots are the frames TextDelay after the hook, every title and the first and the last subtitle appear.
func textShots(t *Timeline) []shot {
	var shots []shot

	if t.Hook != nil {
		shots = append(shots, shot{at: t.Hook.ReelStart + TextDelay, caption: "hook " + formatSeconds(t.Hook.ReelStart) + secondsUnit})
	}

	for _, title := range t.Titles {
		shots = append(shots, shot{
			at:      title.ReelStart + TextDelay,
			caption: "title " + strconv.Itoa(title.Index) + " " + formatSeconds(title.ReelStart) + secondsUnit,
		})
	}

	if n := len(t.Subtitles); n > 0 {
		first := t.Subtitles[0]
		shots = append(shots, shot{at: first.ReelStart + TextDelay, caption: "sub first " + formatSeconds(first.ReelStart) + secondsUnit})

		if n > 1 {
			last := t.Subtitles[n-1]
			shots = append(shots, shot{at: last.ReelStart + TextDelay, caption: "sub last " + formatSeconds(last.ReelStart) + secondsUnit})
		}
	}

	return shots
}

// overviewShots are the frames every OverviewStep seconds from the start.
func overviewShots(duration float64) []shot {
	n := int(math.Ceil(duration/OverviewStep - epsilon))
	shots := make([]shot, 0, n)

	for i := range n {
		at := float64(i) * OverviewStep
		shots = append(shots, shot{at: at, caption: formatSeconds(at) + secondsUnit})
	}

	return shots
}

func momentShots(at []float64, prefix string) []shot {
	shots := make([]shot, 0, len(at))
	for _, a := range at {
		shots = append(shots, shot{at: a, caption: prefix + formatSeconds(a) + secondsUnit})
	}

	return shots
}

// formatSeconds is a moment with hundredths: "12.31".
func formatSeconds(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, floatBits)
}
