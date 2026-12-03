package reel

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLayoutSheet(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		n        int
		expected sheetLayout
	}{
		{name: "one frame", n: 1, expected: sheetLayout{Cols: 1, Rows: 1, Width: 376, Height: 656}},
		{name: "a full row", n: 6, expected: sheetLayout{Cols: 6, Rows: 1, Width: 2216, Height: 656}},
		{name: "two rows", n: 7, expected: sheetLayout{Cols: 6, Rows: 2, Width: 2216, Height: 1304}},
		{name: "a full sheet", n: MaxSheetFrames, expected: sheetLayout{Cols: 6, Rows: 2, Width: 2216, Height: 1304}},
		{name: "no frames", n: 0, expected: sheetLayout{Cols: 1, Rows: 1, Width: 376, Height: 656}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := layoutSheet(tt.n)

			assert.Equal(t, tt.expected, got)
			assert.LessOrEqual(t, got.Width, MaxSheetWidth)
		})
	}
}

func TestComposeSheet(t *testing.T) {
	t.Parallel()

	red := make([]byte, FrameWidth*FrameHeight*rgbBytes)
	for i := 0; i < len(red); i += rgbBytes {
		red[i] = 200
	}

	l := layoutSheet(3)
	img := composeSheet([][]byte{red, nil, red}, l)

	assert.Equal(t, l.Width, img.Bounds().Dx())
	assert.Equal(t, l.Height, img.Bounds().Dy())

	first, second, third := l.cell(0), l.cell(1), l.cell(2)
	assert.Equal(t, uint8(200), img.RGBAAt(first.X+10, first.Y+10).R, "a frame")
	assert.Equal(t, uint8(missingFrame), img.RGBAAt(second.X+10, second.Y+10).R, "a frame that could not be taken")
	assert.Equal(t, uint8(200), img.RGBAAt(third.X+FrameWidth-1, third.Y+FrameHeight-1).R, "the corner of the last frame")
	assert.Equal(t, uint8(sheetBackground), img.RGBAAt(0, 0).R, "the gap")
}

func TestPages(t *testing.T) {
	t.Parallel()

	shots := func(n int) []shot {
		out := make([]shot, 0, n)
		for i := range n {
			out = append(out, shot{at: float64(i)})
		}

		return out
	}

	tests := []struct {
		name          string
		shots         int
		expectedNames []string
		expectedShots []int
	}{
		{name: "nothing", shots: 0, expectedNames: []string{}, expectedShots: []int{}},
		{name: "one sheet", shots: 5, expectedNames: []string{JointsSheet + sheetSuffix}, expectedShots: []int{5}},
		{name: "a full sheet", shots: MaxSheetFrames, expectedNames: []string{JointsSheet + sheetSuffix}, expectedShots: []int{12}},
		{
			name: "pages", shots: 2*MaxSheetFrames + 2,
			expectedNames: []string{JointsSheet + sheetSuffix, "joints-2.png", "joints-3.png"}, expectedShots: []int{12, 12, 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sheets := pages(FramesDir, JointsSheet, shots(tt.shots))

			names := make([]string, 0, len(sheets))
			counts := make([]int, 0, len(sheets))

			for _, s := range sheets {
				names = append(names, filepath.Base(s.path))
				counts = append(counts, len(s.shots))
			}

			assert.Equal(t, tt.expectedNames, names)
			assert.Equal(t, tt.expectedShots, counts)
		})
	}
}

func TestJointShots(t *testing.T) {
	t.Parallel()

	got := jointShots([]TimelineJoint{
		{ReelTime: 12.32, SrcBefore: 14, SrcAfter: 30, Kind: CutJointKind},
		{ReelTime: 20, SrcBefore: 40, SrcAfter: 41, Kind: PauseJointKind},
	}, 25)

	assert.Equal(t, []shot{
		{at: 12.28, caption: "12.32 s cut before"},
		{at: 12.32, caption: "12.32 s cut after"},
		{at: 19.96, caption: "20.00 s pause before"},
		{at: 20, caption: "20.00 s pause after"},
	}, roundShots(got))
	assert.Zero(t, MaxColumns()%2, "a pair stays on its row")
}

func roundShots(shots []shot) []shot {
	out := make([]shot, 0, len(shots))
	for _, s := range shots {
		out = append(out, shot{at: roundTo(s.at, measurePrecision), caption: s.caption})
	}

	return out
}

func TestTextAndOverviewShots(t *testing.T) {
	t.Parallel()

	tl := &Timeline{
		Hook:      &TimelineHook{ReelStart: 2.67, ReelEnd: 5.4},
		Titles:    []TimelineTitle{{Index: 0, ReelStart: 6.1}},
		Subtitles: []TimelineSubtitle{{Index: 0, ReelStart: 2.71}, {Index: 1, ReelStart: 4}, {Index: 2, ReelStart: 9.5}},
	}

	assert.Equal(t, []shot{
		{at: 2.87, caption: "hook 2.67 s"},
		{at: 6.3, caption: "title 0 6.10 s"},
		{at: 2.91, caption: "sub first 2.71 s"},
		{at: 9.7, caption: "sub last 9.50 s"},
	}, roundShots(textShots(tl)))

	assert.Empty(t, textShots(&Timeline{}))

	assert.Equal(t, []shot{{at: 0, caption: "0.00 s"}, {at: 4, caption: "4.00 s"}, {at: 8, caption: "8.00 s"}}, overviewShots(8.5))
	assert.Len(t, overviewShots(8), 2, "no frame at the very end")
}

func TestClampMoment(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		at       float64
		expected float64
	}{
		{name: "inside", at: 3, expected: 3},
		{name: "before the start", at: -0.04, expected: 0},
		{name: "past the last frame", at: 10.2, expected: 9.96},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.expected, clampMoment(tt.at, 10, 25), 1e-9)
		})
	}
}

func TestStalePages(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for _, name := range []string{"extra.png", "extra-2.png", "extra-3.png", "extra-x.png", "text-3.png"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, FileMode))
	}

	shots := make([]shot, MaxSheetFrames+1)

	sheets := pages(dir, ExtraSheet, shots)

	require.Len(t, sheets, 2)
	assert.Empty(t, sheets[0].stale)
	assert.Equal(t, []string{filepath.Join(dir, "extra-3.png")}, sheets[1].stale, "only the pages past the new ones")
}
