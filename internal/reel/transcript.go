package reel

import (
	"strconv"
	"strings"

	"github.com/Prokud1n/ai-agents/internal/providers/ffmpeg"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// wordIDPrefix starts the id of a word: "w" and its index in Transcript.Words ("w0", "w41").
const wordIDPrefix = "w"

// NoSegment is Word.Segment of a word whose middle is in no segment.
const NoSegment = -1

// Transcript is transcript.json: the transcription.Result of the source with an id and a segment for every word.
// The ids are stable: the agents refer to the words by them, and edits never change transcript.json.
type Transcript struct {
	Language string                  `json:"language"`
	Duration float64                 `json:"duration"`
	Text     string                  `json:"text"`
	Segments []transcription.Segment `json:"segments"`
	Words    []Word                  `json:"words"`
	Loudness *ffmpeg.Loudness        `json:"loudness,omitempty"`
}

// Word is a word of the source with its id ("w<index>") and the index of the segment its middle is in (NoSegment if
// none). Times are seconds from the start of the source. Bursts and Suspect are measured on levels.json (MarkSuspects,
// W2.3): Bursts — the bursts of speech inside the word apart by a silence (only 2 or more: Whisper may have merged a
// repeat into one word), Suspect — that or the word much longer than its letters say. Neither changes the ids.
type Word struct {
	ID      string  `json:"id"`
	Word    string  `json:"word"`
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Segment int     `json:"segment"`
	Bursts  int     `json:"bursts,omitempty"`
	Suspect bool    `json:"suspect,omitempty"`
}

// WordID is the id of the word with the index i.
func WordID(i int) string {
	return wordIDPrefix + strconv.Itoa(i)
}

// NewTranscript makes transcript.json of a transcription result: every word gets its id and segment.
func NewTranscript(r *transcription.Result) *Transcript {
	t := &Transcript{
		Language: r.Language,
		Duration: r.Duration,
		Text:     r.Text,
		Segments: append([]transcription.Segment{}, r.Segments...),
		Words:    make([]Word, 0, len(r.Words)),
		Loudness: r.Loudness,
	}

	for i, w := range r.Words {
		t.Words = append(t.Words, Word{
			ID: WordID(i), Word: w.Word, Start: w.Start, End: w.End, Segment: segmentOf(r.Segments, (w.Start+w.End)/2),
		})
	}

	return t
}

// segmentOf is the index of the first segment whose interval holds t; NoSegment if none does.
func segmentOf(segments []transcription.Segment, t float64) int {
	for i, s := range segments {
		if t >= s.Start && t <= s.End {
			return i
		}
	}

	return NoSegment
}

// Result is the transcript without the ids, for the packages that take a transcription.Result (roughcut, subtitles).
func (t *Transcript) Result() *transcription.Result {
	r := &transcription.Result{
		Language: t.Language,
		Duration: t.Duration,
		Text:     t.Text,
		Segments: append([]transcription.Segment{}, t.Segments...),
		Words:    make([]transcription.Word, 0, len(t.Words)),
		Loudness: t.Loudness,
	}

	for _, w := range t.Words {
		r.Words = append(r.Words, transcription.Word{Word: w.Word, Start: w.Start, End: w.End})
	}

	return r
}

// WordIndex is the index of the word with the id in Words; ok false if there is no such word.
func (t *Transcript) WordIndex(id string) (int, bool) {
	digits, found := strings.CutPrefix(id, wordIDPrefix)
	if !found || digits == "" || (len(digits) > 1 && digits[0] == '0') {
		return 0, false
	}

	i, err := strconv.Atoi(digits)
	if err != nil || i < 0 || i >= len(t.Words) || t.Words[i].ID != id {
		return 0, false
	}

	return i, true
}

// Index is the dictionary of the word ids to their indexes in Words.
func (t *Transcript) Index() map[string]int {
	index := make(map[string]int, len(t.Words))
	for i, w := range t.Words {
		index[w.ID] = i
	}

	return index
}

// SpanDuration is the length of the speech from the start of the word from to the end of the word to (indexes, from ≤
// to), seconds.
func (t *Transcript) SpanDuration(from, to int) float64 {
	return t.Words[to].End - t.Words[from].Start
}
