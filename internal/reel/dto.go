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
	// Marked: all the files were there, only the suspect words of transcript.json were marked (W2.3).
	Marked bool
	// Suspects is the number of the suspect words of transcript.json (Word.Suspect).
	Suspects int
}

// RenderData is the input of Renderer.Render.
type RenderData struct {
	// Cut is cut.json of a round (edits/<slug>/vN/cut.json).
	Cut string
	// Out is the round directory reel.mp4 and timeline.json are written to; its parent is the source directory.
	Out string
}

// RenderResult is what Renderer.Render made.
type RenderResult struct {
	Timeline *Timeline
	// Files are reel.mp4 and timeline.json.
	Files []string
	// FontFallbacks are the fonts of the style libass replaced (the reel is rendered, not in the brand fonts).
	FontFallbacks []string
}
