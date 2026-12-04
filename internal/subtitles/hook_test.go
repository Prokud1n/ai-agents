package subtitles

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHookKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected [2]int
	}{
		{name: "the longest word", input: "ТРИ ОШИБКИ В ПЛАНКЕ", expected: [2]int{1, 2}},
		{name: "a number with its word", input: "ПРЕСС ЗА 10 МИНУТ", expected: [2]int{2, 4}},
		{name: "a number with a unit", input: "МИНУС 5КГ ЗА МЕСЯЦ", expected: [2]int{1, 2}},
		{name: "a number at the end", input: "ПЛАНКА 30", expected: [2]int{1, 2}},
		{name: "short words only", input: "ТАК НЕ НАДО", expected: [2]int{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, hookKey(strings.Fields(tt.input)))
		})
	}
}
