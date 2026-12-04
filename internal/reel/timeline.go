package reel

// Timeline is timeline.json: what reel render (W1.2) made of a cut, read by measure and frames (W1.3). Times are
// seconds of the reel (reel_*) or of the source (src_*).
type Timeline struct {
	Duration  float64            `json:"duration"`
	FPS       string             `json:"fps"`
	Parts     []TimelinePart     `json:"parts"`
	Joints    []TimelineJoint    `json:"joints"`
	Words     []TimelineWord     `json:"words"`
	Subtitles []TimelineSubtitle `json:"subtitles"`
	Titles    []TimelineTitle    `json:"titles"`
	Hook      *TimelineHook      `json:"hook,omitempty"`
	Loudness  *TimelineLoudness  `json:"loudness,omitempty"`
}

// PartKind is what a part of the reel is.
type PartKind string

const (
	TeaserPartKind PartKind = "teaser"
	MainPartKind   PartKind = "main"
)

// TimelinePart is a piece of the source in the reel after the cut points were placed by the sound and the pauses
// inside the segments compressed: one segment of cut.json may become several parts. From and To are the ids of its
// first and last word.
type TimelinePart struct {
	Kind      PartKind `json:"kind"`
	From      string   `json:"from"`
	To        string   `json:"to"`
	SrcStart  float64  `json:"src_start"`
	SrcEnd    float64  `json:"src_end"`
	ReelStart float64  `json:"reel_start"`
	ReelEnd   float64  `json:"reel_end"`
	Zoom      float64  `json:"zoom"`
}

// JointKind is why the reel jumps from one point of the source to another.
type JointKind string

const (
	// TeaserJointKind: the end of the teaser.
	TeaserJointKind JointKind = "teaser"
	// CutJointKind: the border of two segments of cut.json.
	CutJointKind JointKind = "cut"
	// PauseJointKind: a compressed pause inside a segment.
	PauseJointKind JointKind = "pause"
)

// TimelineJoint is a place where the reel goes from one point of the source to another.
type TimelineJoint struct {
	ReelTime   float64   `json:"reel_time"`
	SrcBefore  float64   `json:"src_before"`
	SrcAfter   float64   `json:"src_after"`
	WordBefore string    `json:"word_before"`
	WordAfter  string    `json:"word_after"`
	Kind       JointKind `json:"kind"`
}

// TimelineWord is a word in the reel; Part is the index of its part.
type TimelineWord struct {
	ID        string  `json:"id"`
	ReelStart float64 `json:"reel_start"`
	ReelEnd   float64 `json:"reel_end"`
	Part      int     `json:"part"`
}

// TimelineSubtitle is when a subtitle of cut.json (Index) is shown: from the sound of its first word. UnderHook says
// where the hook put it (empty: nothing): "below" — it is shown at its time under the lines of the hook.
type TimelineSubtitle struct {
	Index     int       `json:"index"`
	Text      string    `json:"text"`
	ReelStart float64   `json:"reel_start"`
	ReelEnd   float64   `json:"reel_end"`
	UnderHook UnderHook `json:"under_hook,omitempty"`
}

// UnderHook is where the hook put a subtitle.
type UnderHook string

// BelowUnderHook: the subtitle is shown with the hook, at its time, under the hook's lines (W2.2: the subtitles are
// never shifted to the end of the hook nor hidden under it any more).
const BelowUnderHook UnderHook = "below"

// hiddenUnderHook is what timeline.json of before W2.2 says of a subtitle the hook hid: measure keeps it not shown.
const hiddenUnderHook UnderHook = "hidden"

// TimelineTitle is when a title of cut.json (Index) is shown.
type TimelineTitle struct {
	Index     int       `json:"index"`
	Kind      TitleKind `json:"kind"`
	Text      string    `json:"text"`
	ReelStart float64   `json:"reel_start"`
	ReelEnd   float64   `json:"reel_end"`
}

// TimelineHook is when the hook is shown.
type TimelineHook struct {
	ReelStart float64  `json:"reel_start"`
	ReelEnd   float64  `json:"reel_end"`
	Lines     []string `json:"lines"`
}

// TimelineLoudness is the loudness of the reel: LUFS and dBTP.
type TimelineLoudness struct {
	Integrated float64 `json:"integrated"`
	TruePeak   float64 `json:"true_peak"`
}

// Measure is measure.json (W1.3): what the reel sounds and looks like, measured on reel.mp4.
type Measure struct {
	Duration float64 `json:"duration"`
	// ThresholdSource is where the threshold of speech of the joints and pauses came from.
	ThresholdSource ThresholdSource   `json:"threshold_source"`
	Loudness        *MeasureLoudness  `json:"loudness,omitempty"`
	Pauses          []MeasurePause    `json:"pauses"`
	Joints          []MeasureJoint    `json:"joints"`
	Subtitles       []MeasureSubtitle `json:"subtitles"`
	Titles          []MeasureTitle    `json:"titles"`
	Luma            *Luma             `json:"luma,omitempty"`
	// TeaserDuration is how long the teaser is in the reel, seconds (0 — no teaser; W2.3).
	TeaserDuration float64 `json:"teaser_duration"`
	// SuspectWords are the words of the reel Whisper may have merged or stretched (MarkSuspects, W2.3), in the order of
	// the reel: the editor and the critic do not hear the sound.
	SuspectWords []MeasureSuspectWord `json:"suspect_words"`
}

// MeasureSuspectWord is a suspect word of the reel: its id, its time in the reel, the bursts of speech in it (0 —
// suspect by its length) and its length in the source by Whisper, seconds.
type MeasureSuspectWord struct {
	ID        string  `json:"id"`
	ReelStart float64 `json:"reel_start"`
	ReelEnd   float64 `json:"reel_end"`
	Bursts    int     `json:"bursts"`
	Duration  float64 `json:"duration"`
}

// MeasureLoudness is the loudness of the reel: LUFS, dBTP and the loudness range, LU.
type MeasureLoudness struct {
	Integrated float64 `json:"integrated"`
	TruePeak   float64 `json:"true_peak"`
	LRA        float64 `json:"lra"`
}

// MeasurePause is a silence in the sound of the reel.
type MeasurePause struct {
	ReelStart float64 `json:"reel_start"`
	ReelEnd   float64 `json:"reel_end"`
	Length    float64 `json:"length"`
}

// MeasureJoint is the level of the sound of the reel around a joint, dBFS; SpeechAtCut — above the threshold.
type MeasureJoint struct {
	ReelTime    float64   `json:"reel_time"`
	Kind        JointKind `json:"kind"`
	DBBefore    float64   `json:"db_before"`
	DBAfter     float64   `json:"db_after"`
	Threshold   float64   `json:"threshold"`
	SpeechAtCut bool      `json:"speech_at_cut"`
	// SameSource: the reel goes on where the source goes on (src_before = src_after): a change of the zoom between
	// two neighbouring pieces, not a splice.
	SameSource bool `json:"same_source,omitempty"`
}

// MeasureSubtitle: Lag is the start of the subtitle minus the start of the sound of its first word, Shown how long it
// is shown, seconds.
type MeasureSubtitle struct {
	Index int         `json:"index"`
	Lag   float64     `json:"lag"`
	Onset OnsetSource `json:"onset"`
	Shown float64     `json:"shown"`
	// UnderHook is timeline.json's: below — shown at its time under the hook (the lag as of any subtitle).
	UnderHook UnderHook `json:"under_hook,omitempty"`
}

// MeasureTitle: Lag is the start of the title minus the start of the sound of its word At, seconds; Shown (the topic
// only) how long it is on the screen by timeline.json, seconds — under MinTopicShown the topic flashes by.
type MeasureTitle struct {
	Index int         `json:"index"`
	Lag   float64     `json:"lag"`
	Onset OnsetSource `json:"onset"`
	Shown *float64    `json:"shown,omitempty"`
}

// OnsetSource is how the start of the sound of a word was found for a lag.
type OnsetSource string

const (
	// SoundOnsetSource: by the levels of the reel (the rise of the sound near the word).
	SoundOnsetSource OnsetSource = "sound"
	// WhisperOnsetSource: the levels did not show it (speech goes on from the word before, no threshold): the start of
	// the word by Whisper; such a lag is not evidence.
	WhisperOnsetSource OnsetSource = "whisper"
	// NoOnsetSource: the word is not in the reel (lag 0).
	NoOnsetSource OnsetSource = "none"
)

// Retranscribe is retranscribe.json (W1.3): Whisper on the sound of reel.mp4 against the intended text (normalized:
// lower case, no punctuation, ё → е).
type Retranscribe struct {
	Intended string             `json:"intended"`
	Heard    string             `json:"heard"`
	Match    float64            `json:"match"`
	Diffs    []RetranscribeDiff `json:"diffs"`
}

// DiffKind is how the heard text differs from the intended one.
type DiffKind string

const (
	MissingDiffKind DiffKind = "missing"
	ExtraDiffKind   DiffKind = "extra"
	ChangedDiffKind DiffKind = "changed"
)

// RetranscribeDiff is a difference; NearJoint is the nearest joint within the reach of W1.3, nil if none. Number: a
// number is on either side (numbers are compared as digits, so a changed number is a different number).
type RetranscribeDiff struct {
	ReelTime  float64  `json:"reel_time"`
	NearJoint *float64 `json:"near_joint"`
	Intended  string   `json:"intended"`
	Heard     string   `json:"heard"`
	Kind      DiffKind `json:"kind"`
	Number    bool     `json:"number,omitempty"`
}
