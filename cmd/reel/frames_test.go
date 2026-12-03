package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const flagAt = "-at"

func TestParseFramesFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    []string
		expected framesOptions
		failed   bool
	}{
		{name: "dir only", input: []string{flagDir, testOut}, expected: framesOptions{dir: testOut}},
		{
			name:     "moments",
			input:    []string{flagDir, testOut, flagAt, "12.5, 30,0"},
			expected: framesOptions{dir: testOut, at: []float64{12.5, 30, 0}},
		},
		{name: "no dir", input: []string{flagAt, "1"}, failed: true},
		{name: "negative moment", input: []string{flagDir, testOut, flagAt, "-1"}, failed: true},
		{name: "empty moment", input: []string{flagDir, testOut, flagAt, "1,,2"}, failed: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var output bytes.Buffer

			got, err := parseFramesFlags(tt.input, &output)
			if tt.failed {
				require.ErrorIs(t, err, errUsage)
				assert.Contains(t, output.String(), "usage: "+framesUsage)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestRunW13WithoutRound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		args     []string
		expected string
	}{
		{name: measureName, args: []string{measureName, flagDir}, expected: "not a rendered round"},
		{name: retranscribeName, args: []string{retranscribeName, flagDir}, expected: "not a rendered round"},
		{name: framesName, args: []string{framesName, flagAt, "1", flagDir}, expected: "no source file src.*"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			code, stdout, stderr := runCaptured(t, append(tt.args, t.TempDir())...)

			assert.Equal(t, exitFailure, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tt.expected)
		})
	}
}
