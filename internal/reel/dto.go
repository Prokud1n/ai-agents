package reel

// PrepareData is the input of Preparer.Prepare.
type PrepareData struct {
	// Source is the video of the run (edits/<slug>/src.*).
	Source string
	// Dir is the source directory the files are written to (edits/<slug>/).
	Dir string
	// Language is an ISO 639-1 code; empty means WHISPER_LANGUAGE.
	Language string
	// Force replaces an existing transcript.json (its word ids change).
	Force bool
}

// PrepareResult is what Preparer.Prepare made.
type PrepareResult struct {
	Words    int
	Duration float64
	// Contrast: the sound tells speech from silence (levels.json has a threshold).
	Contrast bool
	// Files are transcript.json, levels.json and source.json.
	Files []string
	// Reused: transcript.json was there and kept (Whisper not called), only the missing files were made.
	Reused bool
}
