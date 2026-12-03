package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/reel"
	"github.com/Prokud1n/ai-agents/internal/transcription"
)

var commandNames = []string{"transcribe", "validate", "render", "measure", "retranscribe", "frames"}

func runCaptured(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()

	var out, errOut bytes.Buffer

	code = run(t.Context(), args, &streams{stdout: &out, stderr: &errOut})

	return code, out.String(), errOut.String()
}

func TestRunDispatch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		args         []string
		expectedCode int
		stdout       []string
		stderr       []string
	}{
		{name: "no command", expectedCode: exitUsage, stderr: append([]string{"usage: reel <command>"}, commandNames...)},
		{name: "help", args: []string{"help"}, expectedCode: exitOK, stdout: commandNames},
		{name: "-h", args: []string{"-h"}, expectedCode: exitOK, stdout: []string{"usage: reel <command>"}},
		{
			name: "unknown command", args: []string{"publish"}, expectedCode: exitUsage,
			stderr: []string{`reel: unknown command "publish"`, "usage: reel <command>"},
		},
		{
			name: "help of a command", args: []string{"validate", "-h"}, expectedCode: exitOK,
			stderr: []string{"usage: reel validate -cut CUT [-dir DIR]", "-cut"},
		},
		{
			name: "bad flags", args: []string{"transcribe", "-in", "a.mp4"}, expectedCode: exitFailure,
			stderr: []string{"usage: reel transcribe", "reel transcribe: failed to parse flags: missing required flag: -out"},
		},
		{
			name: "render is a stub", args: []string{"render", "-cut", "cut.json"}, expectedCode: exitFailure,
			stderr: []string{"reel render: render: not implemented yet (W1.2/W1.3)"},
		},
		{
			name: "measure is a stub", args: []string{"measure"}, expectedCode: exitFailure,
			stderr: []string{"not implemented yet"},
		},
		{
			name: "retranscribe is a stub", args: []string{"retranscribe"}, expectedCode: exitFailure,
			stderr: []string{"not implemented yet"},
		},
		{
			name: "frames is a stub", args: []string{"frames"}, expectedCode: exitFailure,
			stderr: []string{"not implemented yet"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			code, stdout, stderr := runCaptured(t, tt.args...)

			assert.Equal(t, tt.expectedCode, code)

			for _, s := range tt.stdout {
				assert.Contains(t, stdout, s)
			}

			for _, s := range tt.stderr {
				assert.Contains(t, stderr, s)
			}
		})
	}
}

func TestCommandsAreUnique(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(commandNames))
	for _, c := range commands() {
		names = append(names, c.name)

		assert.NotEmpty(t, c.summary, c.name)
		assert.Contains(t, c.usage, "reel "+c.name, c.name)
		assert.NotNil(t, c.run, c.name)
	}

	assert.Equal(t, commandNames, names)
}

func TestParseTranscribeFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		input       []string
		expected    transcribeOptions
		expectedErr error
	}{
		{name: "required", input: []string{"-in", "src.mov", "-out", "edits/x"}, expected: transcribeOptions{in: "src.mov", out: "edits/x"}},
		{
			name:     "language",
			input:    []string{"-in", "src.mov", "-out", "edits/x", "-lang", "en"},
			expected: transcribeOptions{in: "src.mov", out: "edits/x", lang: "en"},
		},
		{name: "no input", input: []string{"-out", "edits/x"}, expectedErr: errMissingFlag},
		{name: "no output", input: []string{"-in", "src.mov"}, expectedErr: errMissingFlag},
		{name: "extra argument", input: []string{"-in", "src.mov", "-out", "x", "more"}, expectedErr: errExtraArgs},
		{name: "help", input: []string{"-h"}, expectedErr: flag.ErrHelp},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var output bytes.Buffer

			got, err := parseTranscribeFlags(tt.input, &output)
			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				assert.Contains(t, output.String(), "usage: "+transcribeUsage)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestParseValidateFlags(t *testing.T) {
	t.Parallel()

	cut := filepath.Join("edits", "slug", "v2", reel.CutFile)

	tests := []struct {
		name     string
		input    []string
		expected validateOptions
		failed   bool
	}{
		{name: "dir from the cut", input: []string{"-cut", cut}, expected: validateOptions{cut: cut, dir: filepath.Join("edits", "slug")}},
		{name: "dir given", input: []string{"-cut", cut, "-dir", "src"}, expected: validateOptions{cut: cut, dir: "src"}},
		{name: "no cut", input: []string{"-dir", "src"}, failed: true},
		{name: "unknown flag", input: []string{"-cut", cut, "-out", "x"}, failed: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var output bytes.Buffer

			got, err := parseValidateFlags(tt.input, &output)
			if tt.failed {
				require.Error(t, err)
				assert.Contains(t, output.String(), "usage: "+validateUsage)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

// writeRun writes a run of a synthetic transcript (40 words, 0.6 s apart) and the cut into edits/<slug>/v1/.
func writeRun(t *testing.T, cut string) (cutPath string) {
	t.Helper()

	dir := t.TempDir()
	round := filepath.Join(dir, "v1")
	require.NoError(t, os.Mkdir(round, reel.DirMode))

	src := &transcription.Result{Language: "ru", Duration: 24}
	for i := range 40 {
		start := float64(i) * 0.6
		src.Words = append(src.Words, transcription.Word{Word: "слово", Start: start, End: start + 0.5})
	}

	require.NoError(t, reel.Save(filepath.Join(dir, reel.TranscriptFile), reel.NewTranscript(src)))

	cutPath = filepath.Join(round, reel.CutFile)
	require.NoError(t, os.WriteFile(cutPath, []byte(cut), reel.FileMode))

	return cutPath
}

func TestRunValidate(t *testing.T) {
	t.Parallel()

	const opening = `"version": 1, "opening": {"variant": "hook", "hook": {"lines": ["ХУК"], "animation": "select_box", "zoom": 1}},`

	tests := []struct {
		name         string
		cut          string
		expectedCode int
		stdout       []string
	}{
		{
			name: "valid",
			cut: `{` + opening + `"segments": [{"from": "w0", "to": "w9", "zoom": 1}, {"from": "w20", "to": "w29", "zoom": 1.3}],
				"subtitles": [{"text": "раз", "from": "w0", "to": "w3"}], "subtitle_reveal": "phrase",
				"titles": [{"text": "РАЗДЕЛ", "kind": "section", "at": "w20", "until": "end"}]}`,
			expectedCode: exitOK,
			stdout:       []string{"ok: кусков 2, субтитров 1, заголовков 1, длина рилс по словам 11.8 с"},
		},
		{
			name: "invalid: every error on its own line",
			cut: `{` + opening + `"segments": [{"from": "w0", "to": "w999", "zoom": 1}, {"from": "w20", "to": "w29", "zoom": 2}],
				"subtitles": [], "subtitle_reveal": "words", "titles": []}`,
			expectedCode: exitFailure,
			stdout:       []string{"segments[0].to: w999 not in transcript\nsegments[1].zoom: 2 is out of 1.0–1.6\n"},
		},
		{
			name:         "unknown field",
			cut:          `{` + opening + `"segments": [], "subtitle": []}`,
			expectedCode: exitFailure,
			stdout:       []string{`unknown field "subtitle"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			code, stdout, stderr := runCaptured(t, "validate", "-cut", writeRun(t, tt.cut))

			assert.Equal(t, tt.expectedCode, code, stderr)

			for _, s := range tt.stdout {
				assert.Contains(t, stdout, s)
			}

			if tt.expectedCode != exitOK {
				assert.Contains(t, stderr, "reel validate: cut.json is invalid")
			}
		})
	}
}

func TestRunValidateWithoutTranscript(t *testing.T) {
	t.Parallel()

	code, _, stderr := runCaptured(t, "validate", "-cut", filepath.Join(t.TempDir(), "v1", reel.CutFile))

	assert.Equal(t, exitFailure, code)
	assert.Contains(t, stderr, "failed to read transcript.json")
}
