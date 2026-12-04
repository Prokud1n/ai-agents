package teamchat

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/gateway"
	"github.com/Prokud1n/ai-agents/internal/tasks"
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

// TestNotifierClosesOldVideoDraftInProduction: the decision on an old video draft of the editor answers it in
// «Продакшн», where it was sent; without the topic — in the topic of the task.
func TestNotifierClosesOldVideoDraftInProduction(t *testing.T) {
	t.Parallel()

	const productionID = int64(9)

	tests := []struct {
		name       string
		production int64
		expected   int64
	}{
		{name: "«Продакшн» configured", production: productionID, expected: productionID},
		{name: "no «Продакшн»", expected: testTopicID},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sender := &fakeSender{}
			n := NewNotifier(sender, slog.New(slog.DiscardHandler))
			n.productionTopicID = tt.production

			require.NoError(t, n.CloseDraft(t.Context(), &tasks.CloseDraftData{
				TaskID: testTaskID, Version: 1, Agent: string(gateway.EditorRole), ChatID: testChatID, TopicID: testTopicID,
				MessageID: testDraftID, Decision: tasks.ApproveAction, Video: true,
			}))

			require.Len(t, sender.texts, 1)
			assert.Equal(t, tt.expected, sender.texts[0].Msg.TopicID)
			assert.Equal(t, testDraftID, sender.texts[0].Msg.ReplyTo)
			assert.Equal(t, approvedText, sender.texts[0].Msg.Text)
		})
	}
}
