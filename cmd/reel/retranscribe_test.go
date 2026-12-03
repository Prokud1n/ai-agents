package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/reel"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

// TestRunRetranscribeWithoutKey is not parallel: it clears OPENAI_API_KEY of the process.
func TestRunRetranscribeWithoutKey(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")

	run := t.TempDir()
	round := filepath.Join(run, "v1")
	require.NoError(t, os.Mkdir(round, reel.DirMode))

	src := &transcription.Result{Language: "ru", Duration: 2, Words: []transcription.Word{{Word: "слово", Start: 0.2, End: 0.6}}}
	require.NoError(t, reel.Save(filepath.Join(run, reel.TranscriptFile), reel.NewTranscript(src)))
	require.NoError(t, reel.Save(filepath.Join(round, reel.TimelineFile), &reel.Timeline{
		Duration: 2, Words: []reel.TimelineWord{{ID: "w0", ReelStart: 0.2, ReelEnd: 0.6}},
	}))
	require.NoError(t, os.WriteFile(filepath.Join(round, reel.ReelFile), []byte("reel"), reel.FileMode))

	code, stdout, stderr := runCaptured(t, retranscribeName, flagDir, round)

	assert.Equal(t, exitFailure, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "OPENAI_API_KEY")
	assert.NoFileExists(t, filepath.Join(round, reel.RetranscribeFile))
}
