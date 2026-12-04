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
		cut.Opening.Teaser = &Teaser{From: w4, To: w5}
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
		// Four times, each rounded to milliseconds: the lengths may differ by 1 ms.
		assert.InDelta(t, p.SrcEnd-p.SrcStart, p.ReelEnd-p.ReelStart, 2e-3, "part %d as long as its piece", i)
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

// TestBuildLayoutReelEnd: a part followed by another one ends 0.06–0.1 s after the sound of its last word (a joint),
// the last part of the reel keeps the tail of the end of the source (0.15 s), so the last phrase is not cut short.
func TestBuildLayoutReelEnd(t *testing.T) {
	t.Parallel()

	transcript := layoutWords()

	l, err := buildLayout(&layoutData{
		cut: layoutCut(true), transcript: transcript, levels: spokenLevels(transcript), duration: transcript.Duration,
		rate: testRate,
	})
	require.NoError(t, err)

	soundEnd := transcript.Words[5].End // w5 ends the teaser (w4–w5) and the reel (w0–w5)
	teaser, last := l.parts[0], l.parts[len(l.parts)-1]

	require.Equal(t, TeaserPartKind, teaser.Kind)
	assert.LessOrEqual(t, teaser.SrcEnd, soundEnd+0.1+frameDelta, "a joint: the short tail")
	assert.Equal(t, w5, last.To)
	assert.GreaterOrEqual(t, last.SrcEnd, soundEnd+0.15-1e-3, "the end of the reel: the decay kept")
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

// spoken is a word heard where Whisper starts it.
func spoken(start, end float64) wordTime {
	return wordTime{start: start, end: end, heard: start}
}

func TestSubtitleTimes(t *testing.T) {
	t.Parallel()

	transcript := spokenTranscript(make([][2]float64, 8)...)
	main := map[int]wordTime{
		0: spoken(2.0, 2.4), 1: spoken(2.5, 3.0),
		2: {start: 3.3, end: 3.6, heard: 3.4}, // its sound starts 0.1 s after Whisper's start
		3: spoken(5.0, 5.2), 4: spoken(5.3, 5.5), 5: spoken(19.7, 19.9),
	}
	teaser := map[int]wordTime{4: spoken(0.1, 0.5), 5: spoken(0.6, 1.8)}
	sub := func(from, to string) Subtitle { return Subtitle{Text: "т", From: from, To: to} }

	cut := &Cut{Subtitles: []Subtitle{
		{Text: teaserText, From: w4, To: w5, Part: TeaserSubtitlePart},
		sub(w0, w1), // the next is heard 0.4 s after: held until it
		sub(w2, w2), // from its sound; the next is 1.4 s after: a tail of 0.3 s, at least 0.6 s
		sub(w3, w3), // short and the next right after: not into the next
		sub(w4, w4),
		sub(w5, w5), // at the end of the reel
	}}

	got := subtitleTimes(cut, transcript, textLayout(teaser, main), nil)

	expected := [][2]float64{{0.1, 2.0}, {2.0, 3.4}, {3.4, 4.0}, {5.0, 5.3}, {5.3, 5.9}, {19.7, 20}}
	require.Len(t, got, len(expected))

	for i, e := range expected {
		assert.Equal(t, i, got[i].Index)
		assert.InDelta(t, e[0], got[i].ReelStart, 1e-9, "start of %d", i)
		assert.InDelta(t, e[1], got[i].ReelEnd, 1e-9, "end of %d", i)
		assert.Empty(t, got[i].UnderHook)
	}
}

func TestUnderHook(t *testing.T) {
	t.Parallel()

	hook := &TimelineHook{ReelStart: 2, ReelEnd: 4, Lines: []string{hookText}}

	tests := []struct {
		name     string
		input    TimelineSubtitle
		expected TimelineSubtitle
		noLines  bool
	}{
		{
			name: "wholly under the hook: below it, at its time", input: TimelineSubtitle{ReelStart: 2.1, ReelEnd: 3.1},
			expected: TimelineSubtitle{ReelStart: 2.1, ReelEnd: 3.1, UnderHook: BelowUnderHook},
		},
		{
			name: "starts under it: below it, not shifted", input: TimelineSubtitle{ReelStart: 3.5, ReelEnd: 4.45},
			expected: TimelineSubtitle{ReelStart: 3.5, ReelEnd: 4.45, UnderHook: BelowUnderHook},
		},
		{
			// W2.3: under the hook for 1.0 s — below it, as before.
			name: "under it for 1 s: below it", input: TimelineSubtitle{ReelStart: 3, ReelEnd: 5},
			expected: TimelineSubtitle{ReelStart: 3, ReelEnd: 5, UnderHook: BelowUnderHook},
		},
		{
			// W2.3: started 0.03 s before the hook ended — at its own place, the hook makes no room for it.
			name: "touches its end for 0.03 s: at its place", input: TimelineSubtitle{ReelStart: 3.97, ReelEnd: 5.9},
			expected: TimelineSubtitle{ReelStart: 3.97, ReelEnd: 5.9},
		},
		{
			name: "touches its start for 0.2 s: at its place", input: TimelineSubtitle{ReelStart: 0.5, ReelEnd: 2.2},
			expected: TimelineSubtitle{ReelStart: 0.5, ReelEnd: 2.2},
		},
		{
			name: "a hook without lines: at its place", input: TimelineSubtitle{ReelStart: 2.1, ReelEnd: 3.1},
			expected: TimelineSubtitle{ReelStart: 2.1, ReelEnd: 3.1}, noLines: true,
		},
		{
			name: "after it", input: TimelineSubtitle{ReelStart: 4, ReelEnd: 5},
			expected: TimelineSubtitle{ReelStart: 4, ReelEnd: 5},
		},
		{
			name: "the teaser before it", input: TimelineSubtitle{ReelStart: 0.5, ReelEnd: 2},
			expected: TimelineSubtitle{ReelStart: 0.5, ReelEnd: 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := hook
			if tt.noLines {
				h = &TimelineHook{ReelStart: 2, ReelEnd: 4}
			}

			assert.Equal(t, tt.expected, underHook(tt.input, h))
		})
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

			got := hookTime(cut, transcript, textLayout(nil, map[int]wordTime{0: spoken(2.1, tt.untilEnd)}), testRate)

			assert.InDelta(t, 2.0, got.ReelStart, 1e-9)
			assert.InDelta(t, tt.expected, got.ReelEnd, 1e-9)
			assert.Equal(t, []string{hookText}, got.Lines)
		})
	}
}

func TestTitleTimes(t *testing.T) {
	t.Parallel()

	transcript := spokenTranscript(make([][2]float64, 4)...)
	main := map[int]wordTime{
		0: spoken(3.0, 3.5), 1: spoken(4.0, 4.5), 2: {start: 5.9, end: 6.5, heard: 6.0}, 3: spoken(8.0, 8.5),
	}
	cut := &Cut{Titles: []Title{
		{Text: section1, Kind: SectionTitleKind, At: w0, Until: w1},
		{Text: section2, Kind: SectionTitleKind, At: w2, Until: w2},
		{Text: ctaText, Kind: CTATitleKind, At: w3, Until: UntilEnd},
	}}

	got := titleTimes(cut, transcript, textLayout(nil, main), 4.2)

	expected := []TimelineTitle{
		{Index: 0, Kind: SectionTitleKind, Text: section1, ReelStart: 4.2, ReelEnd: 4.5}, // under the hook: moved
		{Index: 1, Kind: SectionTitleKind, Text: section2, ReelStart: 6.0, ReelEnd: 6.5}, // from the sound of its word
		{Index: 2, Kind: CTATitleKind, Text: ctaText, ReelStart: 8.0, ReelEnd: 20},
	}
	assert.Equal(t, expected, got)
}

// framingParts: the teaser 0–2, the main part 2–3 and 3–6 at 1.3, 6–9 at 1.
func framingParts() []TimelinePart {
	return []TimelinePart{
		{Kind: TeaserPartKind, ReelStart: 0, ReelEnd: 2, Zoom: 1},
		{Kind: MainPartKind, ReelStart: 2, ReelEnd: 3, Zoom: 1.3},
		{Kind: MainPartKind, ReelStart: 3, ReelEnd: 6, Zoom: 1.3},
		{Kind: MainPartKind, ReelStart: 6, ReelEnd: 9, Zoom: 1},
	}
}

func TestHookZoomOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		hookEnd  float64
		zoom     float64
		expected hookZoom
	}{
		{
			name: "a joint 0.2 s after the hook: the scale changes there", hookEnd: 2.8, zoom: 1.5,
			expected: hookZoom{start: 2, end: 3, zoom: 1.5},
		},
		{
			name: "a joint 0.2 s before the hook: the scale changes there", hookEnd: 6.2, zoom: 1.5,
			expected: hookZoom{start: 2, end: 6, zoom: 1.5},
		},
		{
			name: "no joint near, another zoom: in the middle of the speech", hookEnd: 4.5, zoom: 1.5,
			expected: hookZoom{start: 2, end: 4.5, zoom: 1.5, midPhrase: true},
		},
		{
			name: "no joint near, the same zoom: nothing changes", hookEnd: 4.5, zoom: 1.3,
			expected: hookZoom{start: 2, end: 4.5, zoom: 1.3},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := hookZoomOf(framingParts(), &TimelineHook{ReelStart: 2, ReelEnd: tt.hookEnd}, tt.zoom)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestFramingSpans(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		hook     hookZoom
		expected []ffmpeg.FrameSpan
	}{
		{
			name: "the hook at its own zoom, to the joint", hook: hookZoom{start: 2, end: 3, zoom: 1.5},
			expected: []ffmpeg.FrameSpan{
				{Start: 0, End: 2, Zoom: 1, Gray: true}, {Start: 2, End: 3, Zoom: 1.5}, {Start: 3, End: 6, Zoom: 1.3},
				{Start: 6, End: 9, Zoom: 1},
			},
		},
		{
			name: "the hook at its own zoom, in the middle of a part", hook: hookZoom{start: 2, end: 4.5, zoom: 1.5},
			expected: []ffmpeg.FrameSpan{
				{Start: 0, End: 2, Zoom: 1, Gray: true}, {Start: 2, End: 4.5, Zoom: 1.5}, {Start: 4.5, End: 6, Zoom: 1.3},
				{Start: 6, End: 9, Zoom: 1},
			},
		},
		{
			name: "the hook at the zoom of its parts", hook: hookZoom{start: 2, end: 4.5, zoom: 1.3},
			expected: []ffmpeg.FrameSpan{
				{Start: 0, End: 2, Zoom: 1, Gray: true}, {Start: 2, End: 6, Zoom: 1.3}, {Start: 6, End: 9, Zoom: 1},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, framingSpans(framingParts(), tt.hook))
		})
	}
}

// TestBuildLayoutAdjacentPieces: segments that follow one another in the source are cut as one speech and divided in
// the middle of the pause between them — a compressed pause (w2|w3) or a short one left as it is (w4|w5).
func TestBuildLayoutAdjacentPieces(t *testing.T) {
	t.Parallel()

	transcript := layoutWords()
	cut := &Cut{
		Version: CutVersion,
		Opening: Opening{Variant: HookOpeningVariant, Hook: &Hook{Lines: []string{hookText}, Until: w1, Zoom: 1}},
		Segments: []CutSegment{
			{From: w0, To: w2, Zoom: 1}, {From: w3, To: w4, Zoom: 1.3}, {From: w5, To: w5, Zoom: 1},
		},
	}

	for _, levels := range []*ffmpeg.Levels{spokenLevels(transcript), nil} {
		l, err := buildLayout(&layoutData{
			cut: cut, transcript: transcript, levels: levels, duration: transcript.Duration, rate: testRate,
		})
		require.NoError(t, err)
		require.Len(t, l.parts, 3)

		kinds := []JointKind{l.joints[0].Kind, l.joints[1].Kind}
		assert.Equal(t, []JointKind{CutJointKind, CutJointKind}, kinds, "borders of segments, not pauses")
		assert.Equal(t, []float64{1, 1.3, 1}, []float64{l.parts[0].Zoom, l.parts[1].Zoom, l.parts[2].Zoom})
		assert.Equal(t, []string{w0, w3, w5}, []string{l.parts[0].From, l.parts[1].From, l.parts[2].From})

		// The short pause w4|w5 (4.8–4.9) is kept whole and divided in its middle.
		assert.InDelta(t, l.parts[1].SrcEnd, l.parts[2].SrcStart, 1e-9)
		assert.InDelta(t, 4.85, l.parts[1].SrcEnd, frameDelta)
		assert.InDelta(t, l.parts[0].ReelEnd, l.parts[1].ReelStart, 1e-9)
	}
}

// TestBuildLayoutHeard: a word whose sound starts after Whisper's start is heard (and shown) from its sound.
func TestBuildLayoutHeard(t *testing.T) {
	t.Parallel()

	transcript := layoutWords()
	late := layoutWords()
	late.Words[3].Start = 3.85 // the sound of w3 starts 0.15 s after Whisper's start

	l, err := buildLayout(&layoutData{
		cut: layoutCut(false), transcript: transcript, levels: spokenLevels(late), duration: transcript.Duration,
		rate: testRate,
	})
	require.NoError(t, err)

	// In the reel w3 is heard 0.45 s before w4 starts (3.85 and 4.3 in the source), not 0.6 s (Whisper's 3.7).
	assert.InDelta(t, 3.85-4.3, l.main[3].heard-l.main[4].start, 0.011, "w3 from its sound")
	assert.Greater(t, l.main[3].heard, l.main[3].start, "later than Whisper's start (at the start of its part)")
}

// TestTeaserZoom: the teaser is at opening.teaser.zoom (W2.3), in black and white; without it — the whole frame.
func TestTeaserZoom(t *testing.T) {
	t.Parallel()

	transcript := layoutWords()

	tests := []struct {
		name     string
		zoom     float64
		expected float64
	}{
		{name: "no zoom: the whole frame", expected: DefaultTeaserZoom},
		{name: "a close-up", zoom: 1.4, expected: 1.4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cut := layoutCut(true)
			cut.Opening.Teaser.Zoom = tt.zoom

			l, err := buildLayout(&layoutData{
				cut: cut, transcript: transcript, levels: spokenLevels(transcript), duration: transcript.Duration,
				rate: testRate,
			})
			require.NoError(t, err)
			require.Equal(t, TeaserPartKind, l.parts[0].Kind)
			assert.InDelta(t, tt.expected, l.parts[0].Zoom, 1e-9)

			spans := framingSpans(l.parts, hookZoom{start: l.mainStart, end: l.mainStart})
			require.NotEmpty(t, spans)
			assert.InDelta(t, tt.expected, spans[0].Zoom, 1e-9)
			assert.True(t, spans[0].Gray, "the teaser in black and white")
			assert.InDelta(t, l.mainStart, spans[0].End, 1e-9)
		})
	}
}

// TestClearTexts: a subtitle shown with the hook or the topic for less than UnderHookMinOverlap (0.2 s here) ends the
// text when it starts (or starts it when it ends): no overlap, the subtitle at its own place; one shown with it for 1 s
// stands under the hook, which keeps its time.
func TestClearTexts(t *testing.T) {
	t.Parallel()

	hook := &TimelineHook{ReelStart: 2, ReelEnd: 4, Lines: []string{hookText}}
	topic := TimelineTitle{Kind: TopicTitleKind, Text: topicTitle, ReelStart: 4.2, ReelEnd: 6}

	tests := []struct {
		name      string
		sub       TimelineSubtitle
		hook      [2]float64
		topic     [2]float64
		underHook UnderHook
	}{
		{
			name: "a topic started under the hook starts at the end it is shown to",
			sub:  TimelineSubtitle{ReelStart: 3.8, ReelEnd: 4.1}, hook: [2]float64{2, 3.8}, topic: [2]float64{3.8, 6},
		},
		{
			name: "0.2 s with the hook: the hook ends when it starts", sub: TimelineSubtitle{ReelStart: 3.8, ReelEnd: 4.1},
			hook: [2]float64{2, 3.8}, topic: [2]float64{4.2, 6},
		},
		{
			name: "1 s with the hook: under it", sub: TimelineSubtitle{ReelStart: 3, ReelEnd: 4.1},
			hook: [2]float64{2, 4}, topic: [2]float64{4.2, 6}, underHook: BelowUnderHook,
		},
		{
			name: "0.2 s with the end of the topic: it ends when the subtitle starts",
			sub:  TimelineSubtitle{ReelStart: 5.8, ReelEnd: 7}, hook: [2]float64{2, 4}, topic: [2]float64{4.2, 5.8},
		},
		{
			name: "0.1 s with the start of the topic: it starts when the subtitle ends",
			sub:  TimelineSubtitle{ReelStart: 4.1, ReelEnd: 4.3}, hook: [2]float64{2, 4}, topic: [2]float64{4.3, 6},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// The topic's word is heard under the hook (at 3): titleTimes starts it at the end of the hook shown.
			titlesOf := func(hookEnd float64) []TimelineTitle {
				underHook := topic
				if tt.topic[0] < topic.ReelStart {
					underHook.ReelStart = max(3, hookEnd)
				}

				return []TimelineTitle{underHook}
			}

			shown, titles, subs := clearTexts(hook, titlesOf, []TimelineSubtitle{tt.sub})

			assert.InDelta(t, tt.hook[0], shown.ReelStart, 1e-9)
			assert.InDelta(t, tt.hook[1], shown.ReelEnd, 1e-9)
			assert.InDelta(t, tt.topic[0], titles[0].ReelStart, 1e-9)
			assert.InDelta(t, tt.topic[1], titles[0].ReelEnd, 1e-9)
			assert.Equal(t, tt.underHook, subs[0].UnderHook)
			assert.InDelta(t, 4, hook.ReelEnd, 1e-9, "the hook of the zoom keeps its time")
		})
	}

	// A hook without lines draws nothing: its time stays.
	bare := &TimelineHook{ReelStart: 2, ReelEnd: 4}
	shown, titles, _ := clearTexts(bare, func(float64) []TimelineTitle { return nil },
		[]TimelineSubtitle{{ReelStart: 3.8, ReelEnd: 5}})
	assert.Empty(t, titles)
	assert.InDelta(t, 4, shown.ReelEnd, 1e-9)
}
