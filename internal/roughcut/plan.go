package roughcut

// Settings are the margins and the longest pause of a cut, in seconds.
type Settings struct {
	// MaxPause is the longest silence left between words; longer ones are cut down to the margins.
	MaxPause float64
	// PadBefore and PadAfter are kept around words at every cut, so consonants are not clipped.
	PadBefore float64
	PadAfter  float64
}

// Interval is a [Start, End) fragment of the source.
type Interval struct {
	Start float64
	End   float64
}
