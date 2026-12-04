package teamchat

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMessageLink(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		chatID   int64
		topicID  int64
		expected string
	}{
		{name: "message in a topic", chatID: -1001234567890, topicID: 8, expected: "https://t.me/c/1234567890/8/100"},
		{name: "General", chatID: -1001234567890, expected: "https://t.me/c/1234567890/100"},
		{name: "not a supergroup", chatID: -12345, topicID: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, messageLink(tt.chatID, tt.topicID, testMessageID))
		})
	}
}
