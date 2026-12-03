package ffmpeg

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The measurements and the frames of the reel tools (W1.3): the loudness of a rendered file, one frame scaled to a
// small size with a caption, and whether ffmpeg has a filter.
const (
	// filtersOutputLimit of `ffmpeg -filters`: about 500 lines of 80 characters.
	filtersOutputLimit = 256 << 10
	rgbBytes           = 3
	frameCountFlag     = "-frames:v"

	// The caption of a frame: white on a dark box at the bottom.
	captionFontSize = 26
	captionMargin   = 14
	captionBorder   = 6
)

var (
	// ErrNoFrame: the video gave no frame at the moment (past its end, or the picture did not decode).
	ErrNoFrame = errors.New("no frame at the moment")
	// ErrInvalidFrame: the size or the font of a frame are not usable.
	ErrInvalidFrame = errors.New("invalid frame request")

	// captionUnsafe are the characters a caption may not have: drawtext expands '%', and ':', '\', quotes and the
	// like would need escaping in the filter graph.
	captionUnsafe = regexp.MustCompile(`[^A-Za-z0-9 .,+#()-]`)
	// fontNameRe: the font is passed by its file name, ffmpeg runs in its directory (no path to escape).
	fontNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// MeasureLoudness measures the EBU R128 loudness of the first audio stream of a file: the integrated loudness, the
// loudness range and the true peak.
func (r *Runner) MeasureLoudness(ctx context.Context, path string) (*Loudness, error) {
	in, err := localFile(path)
	if err != nil {
		return nil, err
	}

	args := append(commonArgs(), inputArgs(in)...)
	args = append(args, mapFlag, "0:a:0", audioFilterFlag, measureFilter, formatFlag, "null", "-")

	log := newTailBuffer(measureLogTail)
	if _, err := r.run(ctx, r.ffmpegPath, args, log); err != nil {
		return nil, fmt.Errorf("failed to measure the loudness of %s: %w", filepath.Base(path), err)
	}

	loudness := parseLoudness(log.String())
	if loudness == nil {
		return nil, fmt.Errorf("failed to measure the loudness of %s: %w", filepath.Base(path), errNoSummary)
	}

	return loudness, nil
}

// HasFilter reports whether ffmpeg has the filter (`ffmpeg -filters`): drawtext needs ffmpeg built with libfreetype.
func (r *Runner) HasFilter(ctx context.Context, name string) (bool, error) {
	out, err := r.runLimited(ctx, r.ffmpegPath, []string{"-hide_banner", "-nostdin", "-filters"}, filtersOutputLimit)
	if err != nil {
		return false, fmt.Errorf("failed to list the filters of ffmpeg: %w", err)
	}

	return hasFilter(out, name), nil
}

// hasFilter finds the filter in the list of `ffmpeg -filters` (" T.C drawtext  V->V  Draw text …").
func hasFilter(list, name string) bool {
	for line := range strings.SplitSeq(list, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 && fields[1] == name {
			return true
		}
	}

	return false
}

// FrameData is a request of one frame.
type FrameData struct {
	// Path is the video; At the moment, seconds: the frame shown at it.
	Path string
	At   float64
	// Width×Height is the size of the frame: the picture is brought to it by Fit (autorotated by ffmpeg).
	Width  int
	Height int
	Fit    FitMode
	// ToneMap: an HLG/PQ picture is brought to SDR as the render brings it.
	ToneMap bool
	// Caption is drawn at the bottom of the frame with the font FontDir/FontName; empty Caption or FontName — none.
	// Only letters, digits, spaces and .,+#()- are kept.
	Caption  string
	FontDir  string
	FontName string
	// FrameRate of the video: the moment is moved a quarter of a frame back, so the seek keeps the frame shown at it.
	FrameRate float64
}

// Frame returns the frame of the video shown at data.At as RGB24 bytes (Width×Height×3). ErrNoFrame if there is none.
func (r *Runner) Frame(ctx context.Context, data *FrameData) ([]byte, error) {
	if data.Width <= 0 || data.Height <= 0 || data.Width%2 != 0 || data.Height%2 != 0 {
		return nil, fmt.Errorf("frame %dx%d: %w", data.Width, data.Height, ErrInvalidFrame)
	}

	in, err := localFile(data.Path)
	if err != nil {
		return nil, err
	}

	filter, dir, err := frameFilter(data)
	if err != nil {
		return nil, err
	}

	args := append(commonArgs(), seekFlag, formatPrecise(frameSeek(data.At, data.FrameRate)))
	args = append(args, inputArgs(in)...)
	args = append(args, frameCountFlag, "1", "-an", "-vf", filter, "-pix_fmt", "rgb24", formatFlag, "rawvideo", "-")

	size := data.Width * data.Height * rgbBytes

	out, err := r.execute(ctx, dir, r.ffmpegPath, args, nil, newTailBuffer(size))
	if err != nil {
		return nil, fmt.Errorf("failed to get the frame at %s s: %w", formatPrecise(data.At), err)
	}

	if len(out) < size {
		return nil, fmt.Errorf("failed to get the frame at %s s: %w", formatPrecise(data.At), ErrNoFrame)
	}

	return []byte(out[:size]), nil
}

// frameSeek is the seek of the frame shown at the moment (the frame floor(at × rate), with frameSlack of a frame
// forgiven for a moment rounded to milliseconds): a quarter of a frame before its start, as the accurate seek drops
// the frames that start before the seek; not before 0.
func frameSeek(at, frameRate float64) float64 {
	const (
		quarter    = 0.25
		frameSlack = 0.05
	)

	if frameRate <= 0 {
		return max(at, 0)
	}

	start := math.Floor(at*frameRate+frameSlack) / frameRate

	return max(start-quarter/frameRate, 0)
}

// frameFilter is the filter of a frame and the directory ffmpeg runs in (the font's, for drawtext; empty without a
// caption).
func frameFilter(data *FrameData) (filter, dir string, err error) {
	w, h := strconv.Itoa(data.Width), strconv.Itoa(data.Height)

	switch data.Fit {
	case PadFitMode:
		filter = "scale=" + w + ":" + h + ":force_original_aspect_ratio=decrease:force_divisible_by=2," +
			"pad=" + w + ":" + h + ":(ow-iw)/2:(oh-ih)/2:color=black"
	case CropFitMode:
		filter = "scale=" + w + ":" + h + ":force_original_aspect_ratio=increase:force_divisible_by=2,crop=" + w + ":" + h
	default:
		return "", "", fmt.Errorf("%q: %w", data.Fit, ErrInvalidFitMode)
	}

	if data.ToneMap {
		filter += "," + toneMapFilter
	}

	caption := strings.TrimSpace(captionUnsafe.ReplaceAllString(data.Caption, ""))
	if caption == "" || data.FontName == "" {
		return filter, "", nil
	}

	if !fontNameRe.MatchString(data.FontName) {
		return "", "", fmt.Errorf("font %q: %w", data.FontName, ErrInvalidFrame)
	}

	filter += ",drawtext=fontfile=" + data.FontName + ":text='" + caption + "'" +
		":fontsize=" + strconv.Itoa(captionFontSize) + ":fontcolor=white:box=1:boxcolor=black@0.65" +
		":boxborderw=" + strconv.Itoa(captionBorder) +
		":x=(w-text_w)/2:y=h-text_h-" + strconv.Itoa(captionMargin)

	return filter, data.FontDir, nil
}
