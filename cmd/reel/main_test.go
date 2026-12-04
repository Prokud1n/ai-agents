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

const (
	usageHead     = "usage: reel <command>"
	flagCut       = "-cut"
	flagDir       = "-dir"
	flagIn        = "-in"
	flagOut       = "-out"
	flagHelp      = "-h"
	testSource    = "src.mov"
	testOut       = "edits/x"
	testSourceDir = "src"
	missingDir    = "missing required flag: -dir"
)

var commandNames = []string{transcribeName, validateName, renderName, measureName, retranscribeName, framesName}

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
		{name: "no command", expectedCode: exitUsage, stderr: append([]string{usageHead}, commandNames...)},
		{name: "help", args: []string{helpCommand}, expectedCode: exitOK, stdout: append([]string{"exit codes: 0 ok, 1"}, commandNames...)},
		{name: flagHelp, args: []string{flagHelp}, expectedCode: exitOK, stdout: []string{usageHead}},
		{
			name: "unknown command", args: []string{"publish"}, expectedCode: exitUsage,
			stderr: []string{`reel: unknown command "publish"`, usageHead},
		},
		{
			name: "help of a command", args: []string{validateName, flagHelp}, expectedCode: exitOK,
			stderr: []string{"usage: reel validate -cut CUT [-dir DIR]", flagCut},
		},
		{
			name: "missing flag", args: []string{transcribeName, flagIn, "a.mp4"}, expectedCode: exitUsage,
			stderr: []string{"usage: reel transcribe", "reel transcribe: failed to parse flags: invalid command line: missing required flag: -out"},
		},
		{
			name: "unknown flag", args: []string{validateName, "-x"}, expectedCode: exitUsage,
			stderr: []string{"flag provided but not defined: -x"},
		},
		{
			name: "render without -out", args: []string{renderName, flagCut, "cut.json"}, expectedCode: exitUsage,
			stderr: []string{"usage: reel render", "missing required flag: -out"},
		},
		{
			name: "measure needs a round", args: []string{measureName}, expectedCode: exitUsage,
			stderr: []string{"usage: " + measureUsage, missingDir},
		},
		{
			name: "retranscribe needs a round", args: []string{retranscribeName}, expectedCode: exitUsage,
			stderr: []string{"usage: " + retranscribeUsage, missingDir},
		},
		{
			name: "frames needs a directory", args: []string{framesName}, expectedCode: exitUsage,
			stderr: []string{"usage: " + framesUsage, missingDir},
		},
		{
			name: "frames: a bad moment", args: []string{framesName, flagDir, testOut, flagAt, "1,x"}, expectedCode: exitUsage,
			stderr: []string{"-at: bad moment"},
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
		{name: "required", input: []string{flagIn, testSource, flagOut, testOut}, expected: transcribeOptions{in: testSource, out: testOut}},
		{
			name:     "language",
			input:    []string{flagIn, testSource, flagOut, testOut, "-lang", "en"},
			expected: transcribeOptions{in: testSource, out: testOut, lang: "en"},
		},
		{
			name:     "force",
			input:    []string{flagIn, testSource, flagOut, testOut, "-force"},
			expected: transcribeOptions{in: testSource, out: testOut, force: true},
		},
		{name: "no input", input: []string{flagOut, testOut}, expectedErr: errMissingFlag},
		{name: "no output", input: []string{flagIn, testSource}, expectedErr: errMissingFlag},
		{name: "extra argument", input: []string{flagIn, testSource, flagOut, "x", "more"}, expectedErr: errExtraArgs},
		{name: "help", input: []string{flagHelp}, expectedErr: flag.ErrHelp},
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
		{name: "dir from the cut", input: []string{flagCut, cut}, expected: validateOptions{cut: cut, dir: filepath.Join("edits", "slug")}},
		{name: "dir given", input: []string{flagCut, cut, flagDir, testSourceDir}, expected: validateOptions{cut: cut, dir: testSourceDir}},
		{name: "no cut", input: []string{flagDir, testSourceDir}, failed: true},
		{name: "unknown flag", input: []string{flagCut, cut, flagOut, "x"}, failed: true},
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

	const opening = `"version": 1, "opening": {"variant": "hook", "hook": {"lines": ["ХУК"], "until": "w2", "animation": "select_box", "zoom": 1}},`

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
			expectedCode: exitInvalid,
			stdout:       []string{"segments[0].to: w999 not in transcript\nsegments[1].zoom: 2 is out of 1.0–1.6\n"},
		},
		{
			name: "valid with a warning: a long teaser",
			cut: `{"version": 1, "opening": {"variant": "teaser", "teaser": {"from": "w30", "to": "w37", "zoom": 1.2},
				"hook": {"lines": ["ХУК"], "until": "w2", "animation": "select_box", "zoom": 1}},
				"segments": [{"from": "w0", "to": "w9", "zoom": 1}, {"from": "w20", "to": "w29", "zoom": 1.3}],
				"subtitles": [], "subtitle_reveal": "phrase", "titles": []}`,
			expectedCode: exitOK,
			stdout: []string{
				"warning: opening.teaser: the teaser is 4.7 s by its words, the style wants at most 3.5 s",
				"ok: кусков 2",
			},
		},
		{
			name: "a line of the hook wider than the frame",
			cut: `{"version": 1, "opening": {"variant": "hook", "hook": {"lines": ["ЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖЖ"],
				"until": "w2", "animation": "select_box", "zoom": 1}},
				"segments": [{"from": "w0", "to": "w9", "zoom": 1}], "subtitles": [], "subtitle_reveal": "phrase",
				"titles": []}`,
			expectedCode: exitInvalid,
			stdout:       []string{"opening.hook.lines[0]: the line is 1394 px wide at the smallest scale 50 %"},
		},
		{
			name:         "unknown field",
			cut:          `{` + opening + `"segments": [], "subtitle": []}`,
			expectedCode: exitInvalid,
			stdout:       []string{`unknown field "subtitle"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			code, stdout, stderr := runCaptured(t, validateName, flagCut, writeRun(t, tt.cut))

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

	code, _, stderr := runCaptured(t, validateName, flagCut, filepath.Join(t.TempDir(), "v1", reel.CutFile))

	assert.Equal(t, exitFailure, code)
	assert.Contains(t, stderr, "failed to read transcript.json")
}
