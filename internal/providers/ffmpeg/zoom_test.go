package ffmpeg

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The flags of the frames read back by a check.
const (
	videoFilterFlag = "-vf"
	rawVideoFormat  = "rawvideo"
)

func TestZoomWindow(t *testing.T) {
	t.Parallel()

	w, h, x, y := zoomWindow(1080, 1920, 1.09)

	assert.Equal(t, []int{990, 1760, 44, 64}, []int{w, h, x, y},
		"9:16 like the frame, even, the middle across and 40 % of the height fixed")
}
