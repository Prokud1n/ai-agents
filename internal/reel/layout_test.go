package reel

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
)

const (
	w1, w7   = "w1", "w7"
	hookText = "ХУК"
	section1 = "РАЗДЕЛ 1"
	section2 = "РАЗДЕЛ 2"
	ctaText  = "ПРИЗЫВ"

	testRate   = 30.0
	frameDelta = 1.0 / testRate
	levelWin   = 0.01
	loudLevel  = -20.0
	quietLevel = -80.0
)

// spokenTranscript is words of the given times (seconds), synthetic.
func spokenTranscript(times ...[2]float64) *Transcript {
	t := &Transcript{Language: langRU}
	for i, tm := range times {
		t.Words = append(t.Words, Word{ID: WordID(i), Word: "слово", Start: tm[0], End: tm[1]})
	}

	t.Duration = times[len(times)-1][1] + 1

	return t
}

// spokenLevels is a sound loud exactly over the words of the transcript, silent elsewhere.
func spokenLevels(t *Transcript) *ffmpeg.Levels {
	n := int(math.Ceil(t.Duration / levelWin))
	db := make([]float64, n)

	for i := range db {
		db[i] = quietLevel
		at := (float64(i) + half) * levelWin

		for _, w := range t.Words {
			if at >= w.Start && at < w.End {
				db[i] = loudLevel
			}
		}
	}

	return &ffmpeg.Levels{Window: levelWin, DB: db}
}

const half = 0.5

// layoutWords: six words; a long pause (1 s) between w2 and w3.
func layoutWords() *Transcript {
	return spokenTranscript(
		[2]float64{1.0, 1.5}, [2]float64{1.6, 2.1}, [2]float64{2.2, 2.7},
		[2]float64{3.7, 4.2}, [2]float64{4.3, 4.8}, [2]float64{4.9, 5.4},
		[2]float64{6.5, 7.0}, [2]float64{7.1, 7.6},
	)
}

func layoutCut(teaser bool) *Cut {
	cut := &Cut{
		Version: CutVersion,
		Opening: Opening{Variant: HookOpeningVariant, Hook: &Hook{Lines: []string{hookText}, Until: w7, Zoom: 1}},
		Segments: []CutSegment{
			{From: w6, To: w7, Zoom: 1.3},
			{From: w0, To: w5, Zoom: 1},
		},
	}

	if teaser {
		cut.Opening.Variant = TeaserOpeningVariant
		cut.Opening.Teaser = &Span{From: w4, To: w5}
	}

	return cut
}

func TestBuildLayout(t *testing.T) {
	t.Parallel()

	transcript := layoutWords()

	tests := []struct {
		name   string
		levels *ffmpeg.Levels
		teaser bool
		kinds  []JointKind
		parts  []PartKind
	}{
		{
			name: "by the sound: the pause inside a segment is compressed", levels: spokenLevels(transcript),
			kinds: []JointKind{CutJointKind, PauseJointKind}, parts: []PartKind{MainPartKind, MainPartKind, MainPartKind},
		},
		{
			name: "by the margins without levels", kinds: []JointKind{CutJointKind, PauseJointKind},
			parts: []PartKind{MainPartKind, MainPartKind, MainPartKind},
		},
		{
			name: "a teaser first", levels: spokenLevels(transcript), teaser: true,
			kinds: []JointKind{TeaserJointKind, CutJointKind, PauseJointKind},
			parts: []PartKind{TeaserPartKind, MainPartKind, MainPartKind, MainPartKind},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, err := buildLayout(&layoutData{
				cut: layoutCut(tt.teaser), transcript: transcript, levels: tt.levels, duration: transcript.Duration,
				rate: testRate,
			})
			require.NoError(t, err)

			kinds := make([]JointKind, 0, len(l.joints))
			for _, j := range l.joints {
				kinds = append(kinds, j.Kind)
			}

			parts := make([]PartKind, 0, len(l.parts))
			for _, p := range l.parts {
				parts = append(parts, p.Kind)
			}

			assert.Equal(t, tt.kinds, kinds)
			assert.Equal(t, tt.parts, parts)
			assertLayout(t, l, transcript)
		})
	}
}

// assertLayout checks what every layout keeps: the parts follow one another on the frame grid, the segments go in the
// order of the reel (w6–w7 before w0–w5), every word is inside its part, the pauses inside a segment are short.
func assertLayout(t *testing.T, l *reelLayout, transcript *Transcript) {
	t.Helper()

	at := 0.0

	for i, p := range l.parts {
		assert.InDelta(t, at, p.ReelStart, 1e-3, "part %d starts where the one before ends", i)
		assert.InDelta(t, math.Round(p.SrcStart*testRate)/testRate, p.SrcStart, 1e-3, "part %d on the grid", i)
		assert.InDelta(t, p.SrcEnd-p.SrcStart, p.ReelEnd-p.ReelStart, 1e-3)
		at = p.ReelEnd
	}

	assert.InDelta(t, at, l.duration, 1e-3)

	first := l.parts[0]
	if first.Kind == TeaserPartKind {
		first = l.parts[1]
		assert.InDelta(t, first.ReelStart, l.mainStart, 1e-3)
	}

	assert.Equal(t, w6, first.From, "the segments in the order of cut.json")

	for _, w := range l.words {
		p := l.parts[w.Part]
		assert.GreaterOrEqual(t, w.ReelStart, p.ReelStart-1e-3, w.ID)
		assert.LessOrEqual(t, w.ReelEnd, p.ReelEnd+1e-3, w.ID)
	}

	for _, j := range l.joints {
		if j.Kind != PauseJointKind {
			continue
		}

		before, _ := transcript.WordIndex(j.WordBefore)
		after, _ := transcript.WordIndex(j.WordAfter)
		kept := (j.SrcBefore - transcript.Words[before].End) + (transcript.Words[after].Start - j.SrcAfter)
		assert.LessOrEqual(t, kept, PauseLimit+frameDelta, "the pause %s–%s is compressed", j.WordBefore, j.WordAfter)
		assert.Equal(t, w2, j.WordBefore)
		assert.Equal(t, w3, j.WordAfter)
	}
}

func TestBuildLayoutWordsOfTheTeaser(t *testing.T) {
	t.Parallel()

	transcript := layoutWords()

	l, err := buildLayout(&layoutData{
		cut: layoutCut(true), transcript: transcript, levels: spokenLevels(transcript), duration: transcript.Duration,
		rate: testRate,
	})
	require.NoError(t, err)

	// w4 and w5 are twice: in the teaser and in the main part.
	assert.Len(t, l.words, len(transcript.Words)+2)
	assert.Less(t, l.teaser[4].start, l.mainStart)
	assert.Greater(t, l.main[4].start, l.mainStart)
	assert.Equal(t, 0, l.words[0].Part)
	assert.Equal(t, w4, l.words[0].ID)
}

// textLayout is a layout of a teaser of 2 s and a main part from 2 s, with the words at the given times of the reel.
func textLayout(teaser, main map[int]wordTime) *reelLayout {
	return &reelLayout{teaser: teaser, main: main, mainStart: 2, duration: 20}
}

func TestSubtitleTimes(t *testing.T) {
	t.Parallel()

	transcript := spokenTranscript(make([][2]float64, 8)...)
	main := map[int]wordTime{
		0: {2.0, 2.4}, 1: {2.5, 3.0}, 2: {3.3, 3.6}, 3: {5.0, 5.2}, 4: {5.3, 5.5}, 5: {19.7, 19.9},
	}
	teaser := map[int]wordTime{4: {0.1, 0.5}, 5: {0.6, 1.8}}
	sub := func(from, to string) Subtitle { return Subtitle{Text: "т", From: from, To: to} }

	cut := &Cut{Subtitles: []Subtitle{
		{Text: teaserText, From: w4, To: w5, Part: TeaserSubtitlePart},
		sub(w0, w1), // the next starts 0.3 s after: held until it
		sub(w2, w2), // the next is 1.4 s after: a tail of 0.3 s
		sub(w3, w3), // short and the next right after: not into the next
		sub(w4, w4),
		sub(w5, w5), // at the end of the reel
	}}

	got := subtitleTimes(cut, transcript, textLayout(teaser, main))

	expected := [][2]float64{{0.1, 2.0}, {2.0, 3.3}, {3.3, 3.9}, {5.0, 5.3}, {5.3, 5.9}, {19.7, 20}}
	require.Len(t, got, len(expected))

	for i, e := range expected {
		assert.Equal(t, i, got[i].Index)
		assert.InDelta(t, e[0], got[i].ReelStart, 1e-9, "start of %d", i)
		assert.InDelta(t, e[1], got[i].ReelEnd, 1e-9, "end of %d", i)
	}
}

func TestHookTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		untilEnd float64
		expected float64
	}{
		{name: "a short phrase: 2 s", untilEnd: 3.0, expected: 4.0},
		{name: "to the end of its phrase", untilEnd: 4.8, expected: 4.8},
		{name: "on the frame grid", untilEnd: 4.81, expected: 4.8},
		{name: "at most 3.5 s", untilEnd: 6.4, expected: 5.5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			transcript := spokenTranscript([2]float64{0, 1})
			cut := &Cut{Opening: Opening{Hook: &Hook{Lines: []string{hookText}, Until: w0}}}

			got := hookTime(cut, transcript, textLayout(nil, map[int]wordTime{0: {2.1, tt.untilEnd}}), testRate)

			assert.InDelta(t, 2.0, got.ReelStart, 1e-9)
			assert.InDelta(t, tt.expected, got.ReelEnd, 1e-9)
			assert.Equal(t, []string{hookText}, got.Lines)
		})
	}
}

func TestTitleTimes(t *testing.T) {
	t.Parallel()

	transcript := spokenTranscript(make([][2]float64, 4)...)
	main := map[int]wordTime{0: {3.0, 3.5}, 1: {4.0, 4.5}, 2: {6.0, 6.5}, 3: {8.0, 8.5}}
	cut := &Cut{Titles: []Title{
		{Text: section1, Kind: SectionTitleKind, At: w0, Until: w1},
		{Text: section2, Kind: SectionTitleKind, At: w2, Until: w2},
		{Text: ctaText, Kind: CTATitleKind, At: w3, Until: UntilEnd},
	}}

	got := titleTimes(cut, transcript, textLayout(nil, main), 4.2)

	expected := []TimelineTitle{
		{Index: 0, Kind: SectionTitleKind, Text: section1, ReelStart: 4.2, ReelEnd: 4.5}, // under the hook: moved
		{Index: 1, Kind: SectionTitleKind, Text: section2, ReelStart: 6.0, ReelEnd: 6.5},
		{Index: 2, Kind: CTATitleKind, Text: ctaText, ReelStart: 8.0, ReelEnd: 20},
	}
	assert.Equal(t, expected, got)
}

func TestFramingSpans(t *testing.T) {
	t.Parallel()

	parts := []TimelinePart{
		{Kind: TeaserPartKind, ReelStart: 0, ReelEnd: 2, Zoom: 1},
		{Kind: MainPartKind, ReelStart: 2, ReelEnd: 3, Zoom: 1.3},
		{Kind: MainPartKind, ReelStart: 3, ReelEnd: 6, Zoom: 1.3},
		{Kind: MainPartKind, ReelStart: 6, ReelEnd: 9, Zoom: 1},
	}

	tests := []struct {
		name     string
		hook     *TimelineHook
		zoom     float64
		expected []ffmpeg.FrameSpan
	}{
		{
			name: "the hook at its own zoom", hook: &TimelineHook{ReelStart: 2, ReelEnd: 4.5}, zoom: 1.5,
			expected: []ffmpeg.FrameSpan{
				{Start: 0, End: 2, Zoom: 1, Gray: true}, {Start: 2, End: 4.5, Zoom: 1.5}, {Start: 4.5, End: 6, Zoom: 1.3},
				{Start: 6, End: 9, Zoom: 1},
			},
		},
		{
			name: "the hook at the zoom of its parts", hook: &TimelineHook{ReelStart: 2, ReelEnd: 4.5}, zoom: 1.3,
			expected: []ffmpeg.FrameSpan{
				{Start: 0, End: 2, Zoom: 1, Gray: true}, {Start: 2, End: 6, Zoom: 1.3}, {Start: 6, End: 9, Zoom: 1},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, framingSpans(parts, tt.hook, tt.zoom))
		})
	}
}
