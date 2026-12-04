package roughcut

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

func TestCutSpan(t *testing.T) {
	t.Parallel()

	// Four words; the sound of w0 goes on 0.1 s after its end (eaten by Whisper), w1 and w2 are 1 s apart.
	words := []transcription.Word{
		{Word: "один", Start: 1.0, End: 1.4}, {Word: "два", Start: 1.6, End: 2.0},
		{Word: "три", Start: 3.0, End: 3.4}, {Word: "четыре", Start: 3.5, End: 3.9},
	}
	sound := soundOf(5, [3]float64{1.0, 1.5, testSpeech}, [3]float64{1.6, 2.0, testSpeech},
		[3]float64{3.0, 3.4, testSpeech}, [3]float64{3.5, 3.9, testSpeech})

	tests := []struct {
		name     string
		from, to int
		levels   *ffmpeg.Levels
		expected []Interval
	}{
		{
			name: "by the sound: the pause compressed, the edges at the sound", from: 1, to: 3, levels: sound,
			// w1 starts at its lead after the sound of w0 (1.5), not in it; the pause 2.0–3.0 is cut down to a breath.
			// w3 ends the source, but another part may follow it in the reel: the short tail of a joint.
			expected: []Interval{{Start: 1.533, End: 2.1}, {Start: 2.933, End: 4.0}},
		},
		{
			name: "by the margins without levels", from: 1, to: 3,
			expected: []Interval{{Start: 1.467, End: 2.167}, {Start: 2.867, End: 4.067}},
		},
		{name: "out of the words", from: 2, to: 9},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := CutSpan(&SpanData{
				Words: words, From: tt.from, To: tt.to, Levels: tt.levels, Duration: 5, FrameRate: testFPS, MaxPause: 0.3,
			})

			assert.Len(t, got, len(tt.expected))

			for i, iv := range got {
				assert.InDelta(t, tt.expected[i].Start, iv.Start, 1e-3, "start %d", i)
				assert.InDelta(t, tt.expected[i].End, iv.End, 1e-3, "end %d", i)
				assert.InDelta(t, 0, math.Mod(math.Round(iv.Start*testFPS*1e3), 1e3), 1, "on the frame grid")
			}
		})
	}
}

func TestOnsets(t *testing.T) {
	t.Parallel()

	// The sound of the word starts 0.15 s after Whisper's start (it started the word in the silence); the sound of the
	// second starts 0.05 s before Whisper's.
	early := transcription.Word{Word: "раз", Start: 1.0, End: 1.6}
	late := transcription.Word{Word: "пять", Start: 2.5, End: 3.0}
	sound := soundOf(4, [3]float64{1.15, 1.6, testSpeech}, [3]float64{2.45, 3.0, testSpeech})

	tests := []struct {
		name     string
		onsets   *Onsets
		word     transcription.Word
		from     float64
		expected float64
	}{
		{name: "Whisper early: at the sound", onsets: NewOnsets(sound, SpeechOptions{}), word: early, expected: 1.15},
		{name: "Whisper late: at the sound", onsets: NewOnsets(sound, SpeechOptions{}), word: late, from: 1.6, expected: 2.45},
		{name: "never before from", onsets: NewOnsets(sound, SpeechOptions{}), word: late, from: 2.48, expected: 2.48},
		{name: "without contrast: Whisper's start", onsets: NewOnsets(nil, SpeechOptions{}), word: early, expected: 1.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.expected, tt.onsets.Start(tt.word, tt.from), 0.011)
		})
	}
}

// The sound of a clean source of the first live run of reel render (W1.6), synthetic: the room 62 dB under the speech,
// breaths 34 dB over the room — over the rough cut's threshold (-57.2), under the reel's (-41).
const (
	cleanFloor  = -82.0
	cleanSpeech = -20.0
	cleanBreath = -48.0
	reelBelow   = 21.0
)

// cleanSound is the level of a clean source: the room with the spans at their levels.
func cleanSound(duration float64, spans ...[3]float64) *ffmpeg.Levels {
	l := soundOf(duration, spans...)
	for i, db := range l.DB {
		if db == testFloor {
			l.DB[i] = cleanFloor
		}
	}

	return l
}

func TestSpeechOptionsThreshold(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		options     SpeechOptions
		floor, loud float64
		expected    float64
	}{
		{name: "the rough cut: 40 % of the range", floor: cleanFloor, loud: cleanSpeech, expected: -57.2},
		{
			name: "a clean source: under the loud speech", options: SpeechOptions{BelowLoud: reelBelow},
			floor: cleanFloor, loud: cleanSpeech, expected: -41,
		},
		{
			name: "a noisy source: the share of the range is higher", options: SpeechOptions{BelowLoud: reelBelow},
			floor: -50, loud: cleanSpeech, expected: -38,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.expected, tt.options.Threshold(tt.floor, tt.loud), 1e-9)
		})
	}
}

// keptWithin is how much of [from, to] of the source the intervals keep.
func keptWithin(keep []Interval, from, to float64) float64 {
	total := 0.0
	for _, iv := range keep {
		total += max(min(iv.End, to)-max(iv.Start, from), 0)
	}

	return total
}

// TestCutSpanBreaths: the edges of a piece and its pauses with breaths and the words Whisper stretched over them. With
// the reel's threshold a breath is silence: it stays out of the tail and the start of a piece, a pause with it is
// compressed; with the rough cut's one it is speech and stays.
func TestCutSpanBreaths(t *testing.T) {
	t.Parallel()

	reel := SpeechOptions{BelowLoud: reelBelow}

	tests := []struct {
		name     string
		words    []transcription.Word
		from, to int
		sound    *ffmpeg.Levels
		options  SpeechOptions
		last     bool
		check    func(t *testing.T, keep []Interval)
	}{
		{
			// «два» sounds 1.6–2.0, Whisper stretches it to 2.6 over the room and a breath; «три» is cut.
			name:  "the tail at the sound of a stretched word, the breath before the removed word out",
			words: []transcription.Word{word("раз", 1.0, 1.5), word("два", 1.6, 2.6), word("три", 2.8, 3.2)},
			from:  0, to: 1, options: reel,
			sound: cleanSound(4, [3]float64{1.0, 1.5, cleanSpeech}, [3]float64{1.6, 2.0, cleanSpeech},
				[3]float64{2.3, 2.5, cleanBreath}, [3]float64{2.8, 3.2, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				require.NotEmpty(t, keep)
				end := keep[len(keep)-1].End
				assert.GreaterOrEqual(t, end, 2.0+tailMin-1e-3, "the decay of «два» kept")
				assert.LessOrEqual(t, end, 2.0+tailMax+1e-3, "not to Whisper's end")
			},
		},
		{
			// The decay after the sound of «два», not to Whisper's end over the room and the breath.
			name:  "the end of the reel: the decay of the last phrase",
			words: []transcription.Word{word("раз", 1.0, 1.5), word("два", 1.6, 2.6), word("три", 2.8, 3.2)},
			from:  0, to: 1, options: reel, last: true,
			sound: cleanSound(4, [3]float64{1.0, 1.5, cleanSpeech}, [3]float64{1.6, 2.0, cleanSpeech},
				[3]float64{2.3, 2.5, cleanBreath}, [3]float64{2.8, 3.2, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				require.NotEmpty(t, keep)
				end := keep[len(keep)-1].End
				assert.GreaterOrEqual(t, end, 2.0+edgeTail-1e-3, "the decay of «два» kept")
				assert.LessOrEqual(t, end, 2.0+edgeTail+1/testFPS+1e-3, "not the breath")
			},
		},
		{
			name:  "the rough cut's threshold: the breath is speech and stays in the tail",
			words: []transcription.Word{word("раз", 1.0, 1.5), word("два", 1.6, 2.6), word("три", 2.8, 3.2)},
			from:  0, to: 1,
			sound: cleanSound(4, [3]float64{1.0, 1.5, cleanSpeech}, [3]float64{1.6, 2.0, cleanSpeech},
				[3]float64{2.3, 2.5, cleanBreath}, [3]float64{2.8, 3.2, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				require.NotEmpty(t, keep)
				assert.GreaterOrEqual(t, keep[len(keep)-1].End, 2.5-1e-3)
			},
		},
		{
			// «два» sounds from 1.5, Whisper starts it at 1.15, in the breath 1.2–1.4 after the removed «раз».
			name:  "the start after the breath before the first word",
			words: []transcription.Word{word("раз", 0.5, 0.9), word("два", 1.15, 1.8), word("три", 1.9, 2.3)},
			from:  1, to: 2, options: reel,
			sound: cleanSound(3, [3]float64{0.5, 0.9, cleanSpeech}, [3]float64{1.2, 1.4, cleanBreath},
				[3]float64{1.5, 1.8, cleanSpeech}, [3]float64{1.9, 2.3, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				require.NotEmpty(t, keep)
				assert.GreaterOrEqual(t, keep[0].Start, 1.4-1e-3, "not in the breath")
				assert.LessOrEqual(t, keep[0].Start, 1.5-leadMin+1e-3, "the lead before «два»")
			},
		},
		{
			// Whisper gives «два» 1.4–2.6 with no gap after «раз»: its sound is 2.2–2.6, a breath 1.8–2.0 before it.
			name:  "a pause with a breath inside a stretched word is compressed",
			words: []transcription.Word{word("раз", 1.0, 1.4), word("два", 1.4, 2.6), word("три", 2.7, 3.0)},
			from:  0, to: 2, options: reel,
			sound: cleanSound(4, [3]float64{1.0, 1.4, cleanSpeech}, [3]float64{1.8, 2.0, cleanBreath},
				[3]float64{2.2, 2.6, cleanSpeech}, [3]float64{2.7, 3.0, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				assert.LessOrEqual(t, keepWithinPause(keep), breathPause+0.04, "to a breath of silence")
				assert.InDelta(t, 0.4, keptWithin(keep, 2.2, 2.6), 1e-3, "«два» whole")
			},
		},
		{
			name:  "the rough cut's threshold: the breath stays in the pause",
			words: []transcription.Word{word("раз", 1.0, 1.4), word("два", 1.4, 2.6), word("три", 2.7, 3.0)},
			from:  0, to: 2,
			sound: cleanSound(4, [3]float64{1.0, 1.4, cleanSpeech}, [3]float64{1.8, 2.0, cleanBreath},
				[3]float64{2.2, 2.6, cleanSpeech}, [3]float64{2.7, 3.0, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				assert.Greater(t, keepWithinPause(keep), 0.4)
			},
		},
		{
			// One word of Whisper over two heard ones with 0.8 s of the room between them.
			name:  "a silence inside one word of Whisper is compressed",
			words: []transcription.Word{word("раз", 1.0, 2.4), word("два", 2.5, 2.9)},
			from:  0, to: 1, options: reel,
			sound: cleanSound(4, [3]float64{1.0, 1.4, cleanSpeech}, [3]float64{2.2, 2.4, cleanSpeech},
				[3]float64{2.5, 2.9, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				assert.LessOrEqual(t, keptWithin(keep, 1.4, 2.2), breathPause+0.04)
				assert.InDelta(t, 0.4, keptWithin(keep, 1.0, 1.4), 1e-3)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.check(t, CutSpan(&SpanData{
				Words: tt.words, From: tt.from, To: tt.to, Levels: tt.sound, Duration: 4, FrameRate: testFPS,
				MaxPause: 0.3, Speech: tt.options, LastInReel: tt.last,
			}))
		})
	}
}

// keepWithinPause is the silence the intervals keep between the end of «раз» (1.4) and the sound of «два» (2.2).
func keepWithinPause(keep []Interval) float64 {
	return keptWithin(keep, 1.4, 2.2)
}

// TestQuietEndingWithReelThreshold: a fricative ending under the reel's threshold (over the rough cut's) is kept after
// the speech, up to maxQuietEnding, then the tail.
func TestQuietEndingWithReelThreshold(t *testing.T) {
	t.Parallel()

	const fricative = -46.0

	tests := []struct {
		name     string
		ending   float64 // the end of the fricative after the speech ending at 1.4
		expected float64 // the end of the heard word
	}{
		{name: "a short ending", ending: 1.5, expected: 1.5},
		{name: "a long one: maxQuietEnding of it", ending: 1.7, expected: 1.4 + maxQuietEnding},
		{name: "none", ending: 1.4, expected: 1.4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			levels := newSpeechLevelsWith(cleanSound(3, [3]float64{1.0, 1.4, cleanSpeech},
				[3]float64{1.4, tt.ending, fricative}), SpeechOptions{BelowLoud: reelBelow})
			require.NotNil(t, levels)

			// Whisper ends the word at 1.9, in the silence.
			assert.InDelta(t, tt.expected, levels.cutSpeechEnd(1.9, 1.08, 2.2), 1e-6)
		})
	}
}

func TestCompressSilencesQuietWord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		quiet float64 // the level of «два», sounding 1.25–1.5 right after «раз»; Whisper starts it at 1.2, in «раз»
		check func(t *testing.T, keep []Interval)
	}{
		{
			name: "a word said under the threshold stays, the silence after it is compressed", quiet: -50,
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				assert.InDelta(t, 0.25, keptWithin(keep, 1.25, 1.5), 1e-3, "«два» whole")
				assert.LessOrEqual(t, keptWithin(keep, 1.5, 2.2), breathPause+0.04)
			},
		},
		{
			name: "a word of Whisper in the room is silence", quiet: cleanFloor,
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				assert.LessOrEqual(t, keptWithin(keep, 1.25, 2.2), breathPause+0.04)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			levels := newSpeechLevelsWith(cleanSound(3, [3]float64{1.0, 1.25, cleanSpeech},
				[3]float64{1.25, 1.5, tt.quiet}, [3]float64{2.2, 2.6, cleanSpeech}), SpeechOptions{BelowLoud: reelBelow})
			require.NotNil(t, levels)

			grid := &cutGrid{levels: levels, fps: testFPS, pieces: true}
			words := []transcription.Word{word("раз", 1.0, 1.2), word("два", 1.2, 1.5), word("три", 2.2, 2.6)}

			tt.check(t, grid.compressSilences([]Interval{{Start: 0.9, End: 2.7}}, words, 0.3))
		})
	}
}

// TestCompressSilencesBursts: render breaks a silence where measure does (HeardSpeech) — a click or a burst outside
// the words does not, a burst over a word does; a click right after the speech (the release of a stop) is its part.
func TestCompressSilencesBursts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		burst     [2]float64
		word      bool // a word of Whisper over the burst
		kept      bool // the burst is kept as speech
		intervals int
	}{
		{name: "a click in the middle: one pause", burst: [2]float64{1.79, 1.81}, intervals: 2},
		{name: "a breath outside the words: one pause", burst: [2]float64{1.75, 1.85}, intervals: 2},
		{name: "a word: two pauses", burst: [2]float64{1.75, 1.85}, word: true, kept: true, intervals: 3},
		{
			name: "the release of a stop after the speech: one pause", burst: [2]float64{1.35, 1.37}, kept: true,
			intervals: 2,
		},
		{
			name: "the burst of a stop before the speech: one pause", burst: [2]float64{2.2, 2.23}, kept: true,
			intervals: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			levels := newSpeechLevelsWith(cleanSound(3, [3]float64{1.0, 1.3, cleanSpeech},
				[3]float64{tt.burst[0], tt.burst[1], cleanSpeech}, [3]float64{2.3, 2.6, cleanSpeech}),
				SpeechOptions{BelowLoud: reelBelow})
			require.NotNil(t, levels)

			grid := &cutGrid{levels: levels, fps: testFPS, pieces: true}
			words := []transcription.Word{word("раз", 1.0, 1.3), word("три", 2.3, 2.6)}

			if tt.word {
				words = []transcription.Word{words[0], word("два", tt.burst[0], tt.burst[1]), words[1]}
			}

			keep := grid.compressSilences([]Interval{{Start: 0.9, End: 2.7}}, words, 0.3)

			assert.Len(t, keep, tt.intervals)
			assert.InDelta(t, 0.3, keptWithin(keep, 1.0, 1.3), 1e-3, "«раз» whole")
			assert.InDelta(t, 0.3, keptWithin(keep, 2.3, 2.6), 1e-3, "«три» whole")

			if tt.kept {
				assert.InDelta(t, tt.burst[1]-tt.burst[0], keptWithin(keep, tt.burst[0], tt.burst[1]), 1e-3)
			}
		})
	}
}

// wordWithEnding ends with a quiet fricative after a closure (the synthetic case of W2.2).
const wordWithEnding = "подходах"

func TestCutSpanQuietEndingAfterClosure(t *testing.T) {
	t.Parallel()

	const (
		closure   = -70.0 // the closure before the final fricative: under the ending level
		fricative = -51.0 // over the ending level (-57.2), under the threshold of speech (-41)
	)

	reel := SpeechOptions{BelowLoud: reelBelow}

	tests := []struct {
		name  string
		words []transcription.Word
		from  int
		to    int
		sound *ffmpeg.Levels
		check func(t *testing.T, keep []Interval)
	}{
		{
			// The live case of W2.2: the vowel of «подходах» to 1.5, 40 ms of the closure, «х» for 220 ms, silence;
			// the removed «и» follows.
			name:  "the tail holds the fricative after the closure",
			words: []transcription.Word{word("раз", 0.6, 1.0), word(wordWithEnding, 1.05, 1.55), word("и", 2.3, 2.6)},
			from:  0, to: 1,
			sound: cleanSound(4, [3]float64{0.6, 1.0, cleanSpeech}, [3]float64{1.05, 1.5, cleanSpeech},
				[3]float64{1.5, 1.54, closure}, [3]float64{1.54, 1.76, fricative}, [3]float64{2.3, 2.6, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				require.NotEmpty(t, keep)
				end := keep[len(keep)-1].End
				assert.GreaterOrEqual(t, end, 1.76+tailMin-1e-3, "«х» and the tail after it kept")
				assert.LessOrEqual(t, end, 1.76+tailMax+1e-3, "not into the silence before «и»")
			},
		},
		{
			name:  "a closure longer than the hole ends the sound",
			words: []transcription.Word{word("раз", 0.6, 1.0), word(wordWithEnding, 1.05, 1.5), word("и", 2.3, 2.6)},
			from:  0, to: 1,
			sound: cleanSound(4, [3]float64{0.6, 1.0, cleanSpeech}, [3]float64{1.05, 1.5, cleanSpeech},
				[3]float64{1.5, 1.6, closure}, [3]float64{1.6, 1.82, fricative}, [3]float64{2.3, 2.6, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				require.NotEmpty(t, keep)
				assert.LessOrEqual(t, keep[len(keep)-1].End, 1.5+tailMax+1e-3, "the noise after 0.1 s is not the word")
			},
		},
		{
			// Symmetric: «с» of «сила» at -51 for 200 ms, a hole of 40 ms, the vowel from 1.5; the removed «ну» before.
			name:  "the lead holds the quiet start before a short hole",
			words: []transcription.Word{word("ну", 0.4, 0.7), word("сила", 1.5, 2.0), word("раз", 2.1, 2.5)},
			from:  1, to: 2,
			sound: cleanSound(4, [3]float64{0.4, 0.7, cleanSpeech}, [3]float64{1.26, 1.46, fricative},
				[3]float64{1.46, 1.5, closure}, [3]float64{1.5, 2.0, cleanSpeech}, [3]float64{2.1, 2.5, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				require.NotEmpty(t, keep)
				start := keep[0].Start
				assert.LessOrEqual(t, start, 1.26-leadMin+1e-3, "«с» kept with the lead before it")
				assert.GreaterOrEqual(t, start, 1.26-defaultPadBefore-1/testFPS-1e-3, "not into the silence")
			},
		},
		{
			// Inside the piece: «подходах», the closure, «х», then a pause of 0.8 s before «два» — the pause is compressed
			// after «х», not after the vowel (measure counts «х» as sound too).
			name: "a pause inside the piece keeps the fricative after the closure",
			words: []transcription.Word{
				word("раз", 0.6, 1.0), word(wordWithEnding, 1.05, 1.55), word("два", 2.56, 2.9), word("три", 3.0, 3.4),
			},
			from: 0, to: 3,
			sound: cleanSound(4, [3]float64{0.6, 1.0, cleanSpeech}, [3]float64{1.05, 1.5, cleanSpeech},
				[3]float64{1.5, 1.54, closure}, [3]float64{1.54, 1.76, fricative}, [3]float64{2.56, 2.9, cleanSpeech},
				[3]float64{3.0, 3.4, cleanSpeech}),
			check: func(t *testing.T, keep []Interval) {
				t.Helper()
				require.Len(t, keep, 2, "the pause compressed: %v", keep)
				assert.GreaterOrEqual(t, keep[0].End, 1.76+tailMin-1e-3, "«х» kept before the cut")
				assert.LessOrEqual(t, keep[0].End, 1.76+tailMax+1e-3)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.check(t, CutSpan(&SpanData{
				Words: tt.words, From: tt.from, To: tt.to, Levels: tt.sound, Duration: 4, FrameRate: testFPS,
				MaxPause: 0.3, Speech: reel,
			}))
		})
	}
}

// TestJointEndingNotIntoRemoved: the quiet ending held over a closure never reaches past the border of the sound of the
// removed word (removedBorder): a removed word starting quietly (-51 dB) right after the closure of the kept one stays
// out of the tail; the mirror — a removed word ending quietly right before the closure of the kept one — out of the
// lead.
func TestJointEndingNotIntoRemoved(t *testing.T) {
	t.Parallel()

	const (
		closure = -70.0
		quiet   = -51.0
	)

	reel := SpeechOptions{BelowLoud: reelBelow}

	t.Run("the tail", func(t *testing.T) {
		t.Parallel()

		// «раз» to 1.5, the closure 1.5–1.54, the removed «и» quiet 1.54–1.7, loud 1.7–2.0 (Whisper: 1.6–2.0).
		words := []transcription.Word{word("ну", 0.5, 0.9), word("раз", 1.0, 1.5), word("и", 1.6, 2.0)}
		sound := cleanSound(4, [3]float64{0.5, 0.9, cleanSpeech}, [3]float64{1.0, 1.5, cleanSpeech},
			[3]float64{1.5, 1.54, closure}, [3]float64{1.54, 1.7, quiet}, [3]float64{1.7, 2.0, cleanSpeech})
		border := newSpeechLevelsWith(sound, reel).removedBorder(words[2].Start, words[1].End, backward)

		keep := CutSpan(&SpanData{
			Words: words, From: 0, To: 1, Levels: sound, Duration: 4, FrameRate: testFPS, MaxPause: 0.3, Speech: reel,
		})
		require.NotEmpty(t, keep)
		assert.LessOrEqual(t, keep[len(keep)-1].End, border+1e-3, "not into the removed word")
		assert.GreaterOrEqual(t, keep[len(keep)-1].End, 1.5-1e-3, "the kept word whole")
	})

	t.Run("the lead", func(t *testing.T) {
		t.Parallel()

		// The removed «ну» loud 0.5–0.8, quiet 0.8–0.96 (Whisper: 0.5–0.9), the closure 0.96–1.0, «раз» from 1.0.
		words := []transcription.Word{word("ну", 0.5, 0.9), word("раз", 1.0, 1.5), word("два", 1.6, 2.0)}
		sound := cleanSound(4, [3]float64{0.5, 0.8, cleanSpeech}, [3]float64{0.8, 0.96, quiet},
			[3]float64{0.96, 1.0, closure}, [3]float64{1.0, 1.5, cleanSpeech}, [3]float64{1.6, 2.0, cleanSpeech})
		border := newSpeechLevelsWith(sound, reel).removedBorder(words[0].End, words[1].Start, forward)

		keep := CutSpan(&SpanData{
			Words: words, From: 1, To: 2, Levels: sound, Duration: 4, FrameRate: testFPS, MaxPause: 0.3, Speech: reel,
		})
		require.NotEmpty(t, keep)
		assert.GreaterOrEqual(t, keep[0].Start, border-1e-3, "not into the removed word")
		assert.LessOrEqual(t, keep[0].Start, 1.0+1e-3, "the kept word whole")
	})
}

func TestJointEnding(t *testing.T) {
	t.Parallel()

	const (
		window = 0.01
		ending = -57.0
		low    = -70.0
		high   = -51.0
	)

	run := func(level float64, n int) []float64 {
		out := make([]float64, n)
		for i := range out {
			out[i] = level
		}

		return out
	}

	tests := []struct {
		name     string
		db       []float64
		i, step  int
		expected int
	}{
		{name: "contiguous", db: append(run(high, 10), run(low, 20)...), step: 1, expected: 10},
		{name: "after a hole of 40 ms", db: append(append(run(low, 4), run(high, 22)...), run(low, 20)...), step: 1,
			expected: 26},
		{name: "a hole too long", db: append(append(run(low, 7), run(high, 22)...), run(low, 20)...), step: 1},
		{name: "contiguous: at most maxQuietEnding", db: run(high, 50), step: 1, expected: 15},
		{name: "after a hole: at most MaxJointEnding", db: append(run(low, 2), run(high, 50)...), step: 1, expected: 30},
		{name: "backward", db: append(append(run(low, 5), run(high, 10)...), run(low, 3)...), i: 17, step: -1,
			expected: 13},
		{name: "out of the sound", db: run(high, 3), i: 5, step: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, JointEnding(tt.db, window, ending, tt.i, tt.step))
		})
	}
}

// TestCutSpanTightPauses: a pause of 0.28 s of the room after a quiet ending of 0.12 s is not compressed (the ending is
// the speech's), but the teaser of a reel (TightPauses) counts it from the loud speech — 0.4 s — and keeps the ending
// with the shortest tail and lead.
func TestCutSpanTightPauses(t *testing.T) {
	t.Parallel()

	const fricative = -46.0 // under the reel's threshold (-41), over the rough cut's (-57.2)

	words := []transcription.Word{{Word: "раз", Start: 1.0, End: 1.4}, {Word: "два", Start: 1.8, End: 2.2}}
	sound := cleanSound(3, [3]float64{1.0, 1.4, cleanSpeech}, [3]float64{1.4, 1.52, fricative},
		[3]float64{1.8, 2.2, cleanSpeech})

	tests := []struct {
		name     string
		tight    bool
		min, max float64 // kept of the 0.4 s from the loud speech to the loud speech
	}{
		{name: "a pause inside the main part: as it is", min: 0.4, max: 0.4},
		{name: "a pause inside the teaser: compressed from the loud speech", tight: true, min: 0.22, max: 0.3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			keep := CutSpan(&SpanData{
				Words: words, From: 0, To: 1, Levels: sound, Duration: 3, FrameRate: testFPS, MaxPause: 0.3,
				Speech: SpeechOptions{BelowLoud: reelBelow}, TightPauses: tt.tight,
			})
			require.NotEmpty(t, keep)

			kept := keptWithin(keep, 1.4, 1.8)
			assert.GreaterOrEqual(t, kept, tt.min-1e-6)
			assert.LessOrEqual(t, kept, tt.max+1e-6)
			assert.InDelta(t, 0.12, keptWithin(keep, 1.4, 1.52), 1e-6, "the quiet ending stays")
			assert.InDelta(t, 0.8, keptWithin(keep, 1.0, 1.4)+keptWithin(keep, 1.8, 2.2), 1e-6, "the speech stays")
		})
	}
}
