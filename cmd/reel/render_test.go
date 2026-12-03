package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/reel"
)

func TestRunRenderInvalidCut(t *testing.T) {
	t.Parallel()

	cut := writeRun(t, `{"version": 1, "opening": {"variant": "hook", "hook": {"lines": ["ХУК"], "until": "w2",
		"animation": "select_box", "zoom": 1}}, "segments": [{"from": "w0", "to": "w999", "zoom": 1}],
		"subtitles": [], "subtitle_reveal": "words", "titles": []}`)
	round := filepath.Dir(cut)
	dir := filepath.Dir(round)

	require.NoError(t, reel.Save(filepath.Join(dir, reel.LevelsFile), &reel.Levels{Window: 0.01, DB: []float64{-60}}))
	require.NoError(t, os.WriteFile(filepath.Join(dir, testSource), nil, reel.FileMode))

	code, stdout, stderr := runCaptured(t, renderName, flagCut, cut, flagOut, round)

	assert.Equal(t, exitInvalid, code, stderr)
	assert.Contains(t, stdout, "segments[0].to: w999 not in transcript\n")
	assert.Contains(t, stderr, "reel render: cut.json is invalid")
	assert.NoFileExists(t, filepath.Join(round, reel.ReelFile))
}

// TestRunRenderUnreadableCut: a cut.json that cannot be read is a failure of the run (3), not an invalid cut (1).
func TestRunRenderUnreadableCut(t *testing.T) {
	t.Parallel()

	cut := writeRun(t, `{}`)
	round := filepath.Dir(cut)
	dir := filepath.Dir(round)

	require.NoError(t, reel.Save(filepath.Join(dir, reel.LevelsFile), &reel.Levels{Window: 0.01, DB: []float64{-60}}))
	require.NoError(t, os.WriteFile(filepath.Join(dir, testSource), nil, reel.FileMode))
	require.NoError(t, os.Remove(cut))

	code, stdout, stderr := runCaptured(t, renderName, flagCut, cut, flagOut, round)

	assert.Equal(t, exitFailure, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "failed to read cut.json")
}

func TestParseRenderFlags(t *testing.T) {
	t.Parallel()

	got, err := parseRenderFlags([]string{flagCut, "v1/cut.json", flagOut, "v1"}, io.Discard)

	require.NoError(t, err)
	assert.Equal(t, renderOptions{cut: "v1/cut.json", out: "v1"}, got)
}
