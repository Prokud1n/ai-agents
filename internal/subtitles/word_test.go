package subtitles

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestWordStyleLine: black text on an opaque white plate (BorderStyle 3, the padding as its outline), placed by its
// top left corner inside the plate.
func TestWordStyleLine(t *testing.T) {
	t.Parallel()

	style := DefaultStyle()

	assert.Equal(t, "Style: Word,Manrope Medium,48,&H00111111,&H00111111,&H00FFFFFF,&H00FFFFFF,0,0,0,0,100,100,0,0,"+
		"3,9,0,7,149,389,609,1", wordStyleLine(&style))
}
