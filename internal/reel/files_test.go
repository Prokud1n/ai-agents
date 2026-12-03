package reel

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaveLoad(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, TimelineFile)
	near := 12.31

	timeline := &Timeline{
		Duration:  54.3,
		FPS:       fps30,
		Parts:     []TimelinePart{{Kind: MainPartKind, From: w0, To: w4, SrcStart: 1, SrcEnd: 3, ReelEnd: 2, Zoom: 1}},
		Joints:    []TimelineJoint{{ReelTime: 2, Kind: CutJointKind}},
		Words:     []TimelineWord{},
		Subtitles: []TimelineSubtitle{},
		Titles:    []TimelineTitle{},
		Hook:      &TimelineHook{ReelEnd: 2.5, Lines: []string{"ХУК"}},
	}

	require.NoError(t, Save(path, timeline))

	// Saving again replaces the file.
	timeline.Duration = 55
	require.NoError(t, Save(path, timeline))

	got, err := Load[Timeline](path)
	require.NoError(t, err)
	assert.Equal(t, timeline, got)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(FileMode), info.Mode().Perm())

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temporary file is left")

	diffs := &Retranscribe{Diffs: []RetranscribeDiff{{NearJoint: &near, Kind: MissingDiffKind}, {Kind: ExtraDiffKind}}}
	require.NoError(t, Save(filepath.Join(dir, RetranscribeFile), diffs))

	content, err := os.ReadFile(filepath.Join(dir, RetranscribeFile))
	require.NoError(t, err)
	assert.Contains(t, string(content), `"near_joint": null`, "no joint nearby is null")
}

func TestSaveFailsWithoutDir(t *testing.T) {
	t.Parallel()

	err := Save(filepath.Join(t.TempDir(), "missing", CutFile), validCut())

	require.Error(t, err)
}

func TestLoad(t *testing.T) {
	t.Parallel()

	const validJSON = `{"version": 1, "opening": {"variant": "hook", "hook": {"lines": ["ХУК"], "animation": "none", "zoom": 1}},
		"segments": [{"from": "w0", "to": "w9", "zoom": 1}], "subtitles": [], "subtitle_reveal": "words", "titles": []}`

	tests := []struct {
		name        string
		content     string
		strict      bool
		expectedErr error
		failed      bool
	}{
		{name: "cut", content: validJSON, strict: true},
		{
			name:    "unknown field in cut.json",
			content: `{"version": 1, "segmnets": []}`, strict: true, failed: true,
		},
		{
			name:    "unknown nested field in cut.json",
			content: `{"version": 1, "opening": {"variant": "hook", "hok": {}}}`, strict: true, failed: true,
		},
		{name: "unknown field elsewhere is ignored", content: `{"version": 1, "extra": true}`},
		{name: "trailing value", content: validJSON + ` {}`, strict: true, expectedErr: ErrTrailingData},
		{name: "not JSON", content: `version: 1`, failed: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), CutFile)
			require.NoError(t, os.WriteFile(path, []byte(tt.content), FileMode))

			var err error
			if tt.strict {
				_, err = LoadCut(path)
			} else {
				_, err = Load[Cut](path)
			}

			switch {
			case tt.expectedErr != nil:
				require.ErrorIs(t, err, tt.expectedErr)
			case tt.failed:
				require.Error(t, err)
			default:
				require.NoError(t, err)
			}
		})
	}
}

func TestLoadCutValues(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), CutFile)
	require.NoError(t, Save(path, validCut()))

	got, err := LoadCut(path)
	require.NoError(t, err)
	assert.Equal(t, validCut(), got)
	assert.Empty(t, Validate(got, testTranscript()))
}

func TestLoadMissing(t *testing.T) {
	t.Parallel()

	_, err := Load[Transcript](filepath.Join(t.TempDir(), TranscriptFile))

	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestFindSource(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	_, err := FindSource(dir)
	require.ErrorIs(t, err, ErrNoSource)

	src := filepath.Join(dir, "src.mov")
	require.NoError(t, os.WriteFile(src, nil, FileMode))

	got, err := FindSource(dir)
	require.NoError(t, err)
	assert.Equal(t, src, got)
}

func TestSaveEmptyLists(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    any
		expected []string
	}{
		{
			name:     "timeline",
			input:    &Timeline{},
			expected: []string{`"parts": []`, `"joints": []`, `"words": []`, `"subtitles": []`, `"titles": []`},
		},
		{
			name:     "measure",
			input:    &Measure{},
			expected: []string{`"pauses": []`, `"joints": []`, `"subtitles": []`, `"titles": []`},
		},
		{name: "retranscribe", input: &Retranscribe{}, expected: []string{`"diffs": []`}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "file.json")
			require.NoError(t, Save(path, tt.input))

			content, err := os.ReadFile(filepath.Clean(path))
			require.NoError(t, err)
			assert.NotContains(t, string(content), "null")

			for _, s := range tt.expected {
				assert.Contains(t, string(content), s)
			}
		})
	}
}
