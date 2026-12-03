package reel

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLayoutSheet(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		n, cols  int
		expected sheetLayout
	}{
		{name: "one frame", n: 1, cols: 6, expected: sheetLayout{Cols: 1, Rows: 1, Width: 376, Height: 656}},
		{name: "a full row", n: 6, cols: 6, expected: sheetLayout{Cols: 6, Rows: 1, Width: 2216, Height: 656}},
		{name: "two rows", n: 7, cols: 6, expected: sheetLayout{Cols: 6, Rows: 2, Width: 2216, Height: 1304}},
		{name: "too many columns asked", n: 20, cols: 10, expected: sheetLayout{Cols: 6, Rows: 4, Width: 2216, Height: 2600}},
		{name: "pairs of joints", n: 10, cols: 4, expected: sheetLayout{Cols: 4, Rows: 3, Width: 1480, Height: 1952}},
		{name: "no frames", n: 0, cols: 6, expected: sheetLayout{Cols: 1, Rows: 1, Width: 376, Height: 656}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := layoutSheet(tt.n, tt.cols)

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

	l := layoutSheet(3, MaxColumns())
	img := composeSheet([][]byte{red, nil, red}, l)

	assert.Equal(t, l.Width, img.Bounds().Dx())
	assert.Equal(t, l.Height, img.Bounds().Dy())

	first, second, third := l.cell(0), l.cell(1), l.cell(2)
	assert.Equal(t, uint8(200), img.RGBAAt(first.X+10, first.Y+10).R, "a frame")
	assert.Equal(t, uint8(missingFrame), img.RGBAAt(second.X+10, second.Y+10).R, "a frame that could not be taken")
	assert.Equal(t, uint8(200), img.RGBAAt(third.X+FrameWidth-1, third.Y+FrameHeight-1).R, "the corner of the last frame")
	assert.Equal(t, uint8(sheetBackground), img.RGBAAt(0, 0).R, "the gap")
}

func TestJointSheets(t *testing.T) {
	t.Parallel()

	joints := func(n int) []TimelineJoint {
		out := make([]TimelineJoint, 0, n)
		for i := range n {
			out = append(out, TimelineJoint{ReelTime: float64(i) + 0.5, Kind: CutJointKind})
		}

		return out
	}

	tests := []struct {
		name          string
		joints        int
		expectedNames []string
		expectedShots []int
	}{
		{name: "no joints", joints: 0},
		{name: "one sheet", joints: 3, expectedNames: []string{"joints.png"}, expectedShots: []int{6}},
		{name: "all on one sheet", joints: MaxJointPairs, expectedNames: []string{"joints.png"}, expectedShots: []int{48}},
		{
			name: "two sheets", joints: MaxJointPairs + 6,
			expectedNames: []string{"joints-1.png", "joints-2.png"}, expectedShots: []int{48, 12},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sheets := jointSheets("frames", joints(tt.joints), 30)

			names := make([]string, 0, len(sheets))
			shots := make([]int, 0, len(sheets))

			for _, s := range sheets {
				names = append(names, filepath.Base(s.path))
				shots = append(shots, len(s.shots))
				assert.Zero(t, s.cols%2, "a pair stays on its row")
			}

			if tt.joints == 0 {
				assert.Empty(t, sheets)

				return
			}

			assert.Equal(t, tt.expectedNames, names)
			assert.Equal(t, tt.expectedShots, shots)
		})
	}
}

func TestJointShots(t *testing.T) {
	t.Parallel()

	sheets := jointSheets("frames", []TimelineJoint{{ReelTime: 12.31, Kind: CutJointKind}}, 25)
	require.Len(t, sheets, 1)

	assert.Equal(t, []shot{
		{at: 12.27, caption: "12.31 s cut -1f"},
		{at: 12.35, caption: "12.31 s cut +1f"},
	}, roundShots(sheets[0].shots))
}

func roundShots(shots []shot) []shot {
	out := make([]shot, 0, len(shots))
	for _, s := range shots {
		out = append(out, shot{at: roundTo(s.at, timePrecision), caption: s.caption})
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
