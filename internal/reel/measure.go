package reel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

// lumaShares are the shares of the reel its luma is measured at (MeanLuma takes the key frame at or before each).
var lumaShares = []float64{0.1, 0.25, 0.4, 0.55, 0.7, 0.85}

// ErrNoRound: the round directory has no reel.mp4 or timeline.json (reel render has not run).
var ErrNoRound = errors.New("not a rendered round: reel render writes reel.mp4 and timeline.json")

type reelMeter interface {
	Duration(ctx context.Context, path string) (float64, error)
	MeasureLoudness(ctx context.Context, path string) (*ffmpeg.Loudness, error)
	AudioLevels(ctx context.Context, src string) (*ffmpeg.Levels, error)
	MeanLuma(ctx context.Context, path string, moments []float64, toneMap bool, zoom float64) (ffmpeg.Luma, error)
}

// Measurer measures a rendered round (reel measure): measure.json of reel.mp4 against timeline.json and cut.json of
// the round and levels.json and transcript.json of the source directory (the parent of the round).
type Measurer struct {
	media reelMeter
	log   *slog.Logger
}

func NewMeasurer(media reelMeter, log *slog.Logger) *Measurer {
	return &Measurer{media: media, log: log}
}

// MeasureResult is what Measurer.Measure made.
type MeasureResult struct {
	Path    string
	Measure *Measure
	// Threshold of speech of the reel, dBFS (0 — none), and where it came from.
	Threshold       float64
	ThresholdSource ThresholdSource
}

// roundFiles are the files of a round and its source directory a measurement reads.
type roundFiles struct {
	timeline   *Timeline
	cut        *Cut
	levels     *Levels
	transcript *Transcript
}

// Measure measures the round in dir and writes dir/measure.json.
func (m *Measurer) Measure(ctx context.Context, dir string) (*MeasureResult, error) {
	reelPath := filepath.Join(dir, ReelFile)

	files, err := m.load(dir)
	if err != nil {
		return nil, err
	}

	duration, err := m.media.Duration(ctx, reelPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read the duration of the reel: %w", err)
	}

	loudness, err := m.media.MeasureLoudness(ctx, reelPath)
	if err != nil {
		return nil, fmt.Errorf("failed to measure the reel: %w", err)
	}

	levels, err := m.media.AudioLevels(ctx, reelPath)
	if err != nil {
		return nil, fmt.Errorf("failed to measure the sound levels of the reel: %w", err)
	}

	var sourceLoudness *ffmpeg.Loudness
	if files.transcript != nil {
		sourceLoudness = files.transcript.Loudness
	}

	level, source := SpeechThreshold(files.levels, sourceLoudness, loudness, levels)
	threshold := level.Threshold

	out := &Measure{
		Duration:        roundTo(duration, measurePrecision),
		ThresholdSource: source,
		Loudness: &MeasureLoudness{
			Integrated: loudness.Integrated, TruePeak: loudness.TruePeak, LRA: loudness.Range,
		},
		Pauses: []MeasurePause{},
		Luma:   m.luma(ctx, reelPath, duration),
	}

	scan := &soundScan{levels: levels, threshold: threshold, ending: level.Ending, on: source != NoThreshold}
	if scan.on {
		out.Pauses = FindPauses(levels, level, MinPause, files.timeline.Words)
	}

	out.Joints = scan.joints(files.timeline.Joints)
	out.Subtitles = scan.subtitles(files.timeline, files.cut)
	out.Titles = scan.titles(files.timeline, files.cut)
	out.TeaserDuration = TeaserDuration(files.timeline)
	out.SuspectWords = SuspectWords(files.timeline, files.transcript, files.levels)

	path := filepath.Join(dir, MeasureFile)
	if err := Save(path, out); err != nil {
		return nil, err
	}

	m.log.InfoContext(ctx, "reel: round measured", "dir", dir, "threshold", threshold,
		"threshold_source", string(source), "pauses", len(out.Pauses), "joints", len(out.Joints),
		"teaser_duration", out.TeaserDuration, "suspect_words", len(out.SuspectWords))

	return &MeasureResult{Path: path, Measure: out, Threshold: threshold, ThresholdSource: source}, nil
}

// load reads the files of the round (reel.mp4 must be there) and of the source directory: levels.json and
// transcript.json are optional (the threshold is then counted on the reel).
func (m *Measurer) load(dir string) (*roundFiles, error) {
	if _, err := os.Stat(filepath.Join(dir, ReelFile)); err != nil {
		return nil, fmt.Errorf("failed to find %s in %s: %w: %w", ReelFile, dir, ErrNoRound, err)
	}

	timeline, err := Load[Timeline](filepath.Join(dir, TimelineFile))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoRound, err)
	}

	cut, err := Load[Cut](filepath.Join(dir, CutFile))
	if err != nil {
		return nil, err
	}

	files := &roundFiles{timeline: timeline, cut: cut}
	parent := filepath.Dir(filepath.Clean(dir))

	if files.levels, err = Load[Levels](filepath.Join(parent, LevelsFile)); err != nil {
		m.log.Warn("reel: no levels of the source, the threshold is counted on the reel", "error", err)
	}

	if files.transcript, err = Load[Transcript](filepath.Join(parent, TranscriptFile)); err != nil {
		m.log.Warn("reel: no transcript of the source, the threshold is counted on the reel", "error", err)
	}

	return files, nil
}

// luma measures the picture of the reel; nil when it fails (measure.json goes without it).
func (m *Measurer) luma(ctx context.Context, path string, duration float64) *Luma {
	moments := make([]float64, 0, len(lumaShares))
	for _, share := range lumaShares {
		moments = append(moments, duration*share)
	}

	luma, err := m.media.MeanLuma(ctx, path, moments, false, noZoom)
	if err != nil {
		m.log.WarnContext(ctx, "reel: failed to measure the luma of the reel", "error", err)

		return nil
	}

	return NewLuma(&luma)
}

// soundScan measures the joints and the texts of a timeline on the levels of the reel; without on (no threshold)
// there is no speech at the joints and the onsets are the starts by Whisper.
type soundScan struct {
	levels    *ffmpeg.Levels
	threshold float64
	// ending: the level of the quiet start and end of the speech (SpeechLevel.Ending).
	ending float64
	on     bool
}

func (s *soundScan) joints(joints []TimelineJoint) []MeasureJoint {
	out := make([]MeasureJoint, 0, len(joints))

	for _, j := range joints {
		before, after := JointLevels(s.levels, j.ReelTime, JointReach)
		out = append(out, MeasureJoint{
			ReelTime: j.ReelTime, Kind: j.Kind, DBBefore: before, DBAfter: after, Threshold: s.threshold,
			SpeechAtCut: s.on && max(before, after) > s.threshold, SameSource: SameSource(j),
		})
	}

	return out
}

// onset is the start of the sound of the word in the reel and how it was found: its start by Whisper if the levels do
// not show it.
func (s *soundScan) onset(w spokenWord) (float64, OnsetSource) {
	if !s.on {
		return w.ReelStart, WhisperOnsetSource
	}

	if at, ok := SoundOnset(s.levels, SpeechLevel{Threshold: s.threshold, Ending: s.ending}, w.ReelStart, w.prevEnd,
		OnsetReach); ok {
		return at, SoundOnsetSource
	}

	return w.ReelStart, WhisperOnsetSource
}

func (s *soundScan) subtitles(t *Timeline, cut *Cut) []MeasureSubtitle {
	words := indexReelWords(t)
	out := make([]MeasureSubtitle, 0, len(t.Subtitles))

	for _, sub := range t.Subtitles {
		m := MeasureSubtitle{Index: sub.Index, Onset: NoOnsetSource, UnderHook: sub.UnderHook}
		if sub.UnderHook == hiddenUnderHook {
			// A timeline of before W2.2: the subtitle was not shown — no lag.
			out = append(out, m)

			continue
		}

		m.Shown = roundTo(sub.ReelEnd-sub.ReelStart, measurePrecision)
		if c, ok := element(cut.Subtitles, sub.Index); ok {
			m.Lag, m.Onset = s.lag(words, wordKey{part: partKind(c.Part), id: c.From}, sub.ReelStart)
		}

		out = append(out, m)
	}

	return out
}

func (s *soundScan) titles(t *Timeline, cut *Cut) []MeasureTitle {
	words := indexReelWords(t)
	out := make([]MeasureTitle, 0, len(t.Titles))

	for _, title := range t.Titles {
		m := MeasureTitle{Index: title.Index, Onset: NoOnsetSource}
		if c, ok := element(cut.Titles, title.Index); ok {
			notBefore := 0.0
			if c.Kind == TopicTitleKind && t.Hook != nil {
				// A topic started under the hook is shown from its end (W2.2): its lag counts from there.
				notBefore = t.Hook.ReelEnd
			}

			m.Lag, m.Onset = s.lagFrom(words, wordKey{part: MainPartKind, id: c.At}, title.ReelStart, notBefore)

			if c.Kind == TopicTitleKind {
				m.Shown = new(roundTo(title.ReelEnd-title.ReelStart, measurePrecision))
			}
		}

		out = append(out, m)
	}

	return out
}

// lag is the start of a text minus the onset of the sound of its word, and how the onset was found; 0 and
// NoOnsetSource if the word is not in the reel.
func (s *soundScan) lag(words map[wordKey]spokenWord, key wordKey, start float64) (float64, OnsetSource) {
	return s.lagFrom(words, key, start, 0)
}

// lagFrom is lag against the sound of the word, but not before notBefore (the end of the hook for a topic).
func (s *soundScan) lagFrom(
	words map[wordKey]spokenWord,
	key wordKey,
	start, notBefore float64,
) (float64, OnsetSource) {
	w, ok := words[key]
	if !ok {
		return 0, NoOnsetSource
	}

	onset, source := s.onset(w)

	return roundTo(start-max(onset, notBefore), measurePrecision), source
}

// element is the i-th element of the list; ok false out of its range.
func element[T any](list []T, i int) (T, bool) {
	if i < 0 || i >= len(list) {
		var zero T

		return zero, false
	}

	return list[i], true
}

// sameSourceSlack (s): a joint whose two sides are this close in the source goes on in the source.
const sameSourceSlack = 0.02

// SameSource: the joint goes on where the source goes on — a change of the zoom between neighbouring pieces, not a
// splice.
func SameSource(j TimelineJoint) bool {
	return math.Abs(j.SrcAfter-j.SrcBefore) <= sameSourceSlack
}

// wordKey finds a word of the reel: a word of the teaser may be in the main part too.
type wordKey struct {
	part PartKind
	id   string
}

// spokenWord is a word of the timeline with the end of the word before it in the reel (prevEnd; 0 for the first).
type spokenWord struct {
	TimelineWord

	prevEnd float64
}

// indexReelWords indexes the words of the timeline by their part kind and id (the first, if repeated).
func indexReelWords(t *Timeline) map[wordKey]spokenWord {
	words := make([]TimelineWord, len(t.Words))
	copy(words, t.Words)
	sort.SliceStable(words, func(i, j int) bool { return words[i].ReelStart < words[j].ReelStart })

	index := make(map[wordKey]spokenWord, len(words))
	prevEnd := 0.0

	for _, w := range words {
		kind := MainPartKind
		if w.Part >= 0 && w.Part < len(t.Parts) {
			kind = t.Parts[w.Part].Kind
		}

		key := wordKey{part: kind, id: w.ID}
		if _, ok := index[key]; !ok {
			index[key] = spokenWord{TimelineWord: w, prevEnd: prevEnd}
		}

		prevEnd = w.ReelEnd
	}

	return index
}

// partKind is the kind of the part of a subtitle.
func partKind(p SubtitlePart) PartKind {
	if p == TeaserSubtitlePart {
		return TeaserPartKind
	}

	return MainPartKind
}

// TeaserDuration is how long the teaser of the timeline is in the reel, seconds: the end of its last part (it starts
// the reel); 0 without a teaser.
func TeaserDuration(t *Timeline) float64 {
	end := 0.0

	for _, p := range t.Parts {
		if p.Kind == TeaserPartKind {
			end = max(end, p.ReelEnd)
		}
	}

	return roundTo(end, measurePrecision)
}

// SuspectWords are the words of the timeline (every time they are in the reel, in its order) suspect by the transcript
// and the levels of the source (MarkSuspects: measured here, so a transcript.json of before W2.3 has them too); none
// without the transcript.
func SuspectWords(t *Timeline, transcript *Transcript, levels *Levels) []MeasureSuspectWord {
	out := []MeasureSuspectWord{}
	if transcript == nil {
		return out
	}

	marked := MarkSuspects(transcript, levels)

	words := make([]TimelineWord, len(t.Words))
	copy(words, t.Words)
	sort.SliceStable(words, func(i, j int) bool { return words[i].ReelStart < words[j].ReelStart })

	for _, w := range words {
		i, ok := marked.WordIndex(w.ID)
		if !ok || !marked.Words[i].Suspect {
			continue
		}

		word := marked.Words[i]
		out = append(out, MeasureSuspectWord{
			ID: w.ID, ReelStart: w.ReelStart, ReelEnd: w.ReelEnd, Bursts: word.Bursts,
			Duration: roundTo(word.End-word.Start, measurePrecision),
		})
	}

	return out
}
