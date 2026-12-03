package reel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// The files of a run (edits/<slug>/): the source directory holds the source and what reel transcribe made of it, a
// round directory (v1/, v2/ …) what the agents and the other commands made of a cut.
const (
	TranscriptFile = "transcript.json"
	LevelsFile     = "levels.json"
	SourceFile     = "source.json"
	CutFile        = "cut.json"
	ReelFile       = "reel.mp4"
	TimelineFile   = "timeline.json"
	// RenderLogFile is the stderr of reel render, redirected there by the orchestrator (the command logs to stderr only).
	RenderLogFile    = "render.log"
	MeasureFile      = "measure.json"
	RetranscribeFile = "retranscribe.json"
	FramesDir        = "frames"
	// SourcePattern finds the source (src.mov, src.mp4 …) in the source directory.
	SourcePattern = "src.*"
)

const (
	// FileMode is the mode of the files the commands write: the run is private to the owner.
	FileMode = 0o600
	// DirMode is the mode of the directories they create.
	DirMode = 0o750

	tempPattern = ".*.tmp"
)

var (
	// ErrTrailingData: a JSON file holds more than one value.
	ErrTrailingData = errors.New("unexpected data after the JSON value")
	// ErrNoSource: no src.* in the source directory.
	ErrNoSource = errors.New("no source file " + SourcePattern)
)

// Save writes v to path as indented JSON: through a temporary file in the same directory renamed over path, so a
// reader never sees a half-written file; the file is FileMode.
func Save(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode %s: %w", filepath.Base(path), err)
	}

	return writeAtomic(path, append(data, '\n'))
}

func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+tempPattern)
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", filepath.Base(path), err)
	}

	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }() // best effort: after the rename there is nothing to remove

	if err := f.Chmod(FileMode); err != nil {
		_ = f.Close()

		return fmt.Errorf("failed to set the mode of %s: %w", filepath.Base(path), err)
	}

	if _, err := f.Write(data); err != nil {
		_ = f.Close()

		return fmt.Errorf("failed to write %s: %w", filepath.Base(path), err)
	}

	if err := f.Sync(); err != nil {
		_ = f.Close()

		return fmt.Errorf("failed to write %s: %w", filepath.Base(path), err)
	}

	if err := f.Close(); err != nil {
		return fmt.Errorf("failed to write %s: %w", filepath.Base(path), err)
	}

	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("failed to save %s: %w", filepath.Base(path), err)
	}

	return nil
}

// Load reads a JSON file of the run into a new T. Unknown fields are ignored: the files the commands write may get
// new fields; the decisions of the agents are read strictly (LoadCut).
func Load[T any](path string) (*T, error) {
	return load[T](path, false)
}

// LoadCut reads cut.json strictly: an unknown field is an error (a typo of the agent must not be ignored).
func LoadCut(path string) (*Cut, error) {
	return load[Cut](path, true)
}

func load[T any](path string, strict bool) (*T, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", filepath.Base(path), err)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	if strict {
		dec.DisallowUnknownFields()
	}

	v := new(T)
	if err := dec.Decode(v); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", filepath.Base(path), err)
	}

	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("failed to parse %s: %w", filepath.Base(path), ErrTrailingData)
	}

	return v, nil
}

// FindSource is the path of the source (src.*) in the source directory dir.
func FindSource(dir string) (string, error) {
	matches, err := filepath.Glob(filepath.Join(dir, SourcePattern))
	if err != nil {
		return "", fmt.Errorf("failed to find the source: %w", err)
	}

	if len(matches) == 0 {
		return "", fmt.Errorf("failed to find the source in %s: %w", dir, ErrNoSource)
	}

	return matches[0], nil
}
