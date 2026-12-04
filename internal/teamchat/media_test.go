package teamchat

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/gateway"
)

const (
	testVideoContent = "video-bytes"
	testFileUniqueID = "AgADuniq-1_x"
)

// videoMedia is a file of the test message of the given type, not downloaded.
func videoMedia(mediaType gateway.MediaType) *gateway.Media {
	return &gateway.Media{
		Type:         mediaType,
		FileUniqueID: testFileUniqueID,
		Size:         int64(len(testVideoContent)),
		MIMEType:     "video/quicktime",
		FileName:     "IMG_0001.MOV",
	}
}

func mediaEvent(text string, target gateway.Role, m *gateway.Media) *gateway.Event {
	event := withTarget(messageEvent(text), target)
	event.Topic = gateway.SourcesTopic
	event.Media = m

	return event
}

func inTopic(event *gateway.Event, topic gateway.Topic) *gateway.Event {
	event.Topic = topic

	return event
}

// TestHandlerWantsMedia: the team chat downloads no file, a video for the editor included (the editing is paused).
func TestHandlerWantsMedia(t *testing.T) {
	t.Parallel()

	command := mediaEvent("", gateway.EditorRole, videoMedia(gateway.VideoMediaType))
	command.Type = gateway.CommandEventType

	tests := []struct {
		name  string
		input *gateway.Event
	}{
		{name: "video for the editor", input: mediaEvent("", gateway.EditorRole, videoMedia(gateway.VideoMediaType))},
		{name: "video for the copywriter", input: mediaEvent("", gateway.CopywriterRole, videoMedia(gateway.VideoMediaType))},
		{name: "voice message", input: withTarget(withMedia(messageEvent(""), gateway.VoiceMediaType), gateway.EditorRole)},
		{name: "video note", input: mediaEvent("", gateway.EditorRole, videoMedia(gateway.VideoNoteMediaType))},
		{name: "photo", input: withTarget(withMedia(messageEvent(""), gateway.PhotoMediaType), gateway.DesignerRole)},
		{name: "audio file", input: withTarget(withMedia(messageEvent(""), gateway.AudioMediaType), gateway.EditorRole)},
		{name: "command with a video", input: command},
		{name: "text", input: messageEvent(ideaText)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := NewHandler(&fakeService{}, nil, &fakeSender{}, slog.New(slog.DiscardHandler))

			assert.False(t, h.WantsMedia(tt.input))
		})
	}
}

// TestHandlerMedia: every file gets an honest answer from the bot it was sent to and becomes no task; a video — the
// editing in the chat is paused, send the source directly.
func TestHandlerMedia(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		event    *gateway.Event
		expected []sentText
	}{
		{
			name:     "video in «Исходники»: the editing is paused",
			event:    mediaEvent("", gateway.EditorRole, videoMedia(gateway.VideoMediaType)),
			expected: []sentText{reply(gateway.EditorRole, editingPausedText)},
		},
		{
			name:     "video with a caption: the same answer, the caption is not mentioned",
			event:    mediaEvent(" первые 3 секунды убрать ", gateway.EditorRole, videoMedia(gateway.VideoMediaType)),
			expected: []sentText{reply(gateway.EditorRole, editingPausedText)},
		},
		{
			name:     "video above TELEGRAM_MAX_FILE_SIZE: the same answer",
			event:    mediaEvent("", gateway.EditorRole, &gateway.Media{Type: gateway.VideoMediaType, Size: 3 << 30, TooLarge: true}),
			expected: []sentText{reply(gateway.EditorRole, editingPausedText)},
		},
		{
			name:     "video in «Продакшн» to the copywriter: the copywriter answers the same",
			event:    inTopic(mediaEvent("", gateway.CopywriterRole, videoMedia(gateway.VideoMediaType)), gateway.ProductionTopic),
			expected: []sentText{reply(gateway.CopywriterRole, editingPausedText)},
		},
		{
			name:     "video note is speech: dictate text instead",
			event:    mediaEvent("", gateway.EditorRole, videoMedia(gateway.VideoNoteMediaType)),
			expected: []sentText{reply(gateway.EditorRole, voiceText)},
		},
		{
			name:     "voice message to the copywriter",
			event:    withTarget(withMedia(messageEvent(""), gateway.VoiceMediaType), gateway.CopywriterRole),
			expected: []sentText{reply(gateway.CopywriterRole, voiceText)},
		},
		{
			name:     "audio file with a caption",
			event:    withMedia(messageEvent("послушай"), gateway.AudioMediaType),
			expected: []sentText{reply(gateway.MarketerRole, audioText+captionNote)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := &fakeService{}
			sender := &fakeSender{}
			h := NewHandler(service, nil, sender, slog.New(slog.DiscardHandler))

			require.NoError(t, h.HandleEvent(t.Context(), tt.event))
			assert.Equal(t, tt.expected, sender.texts)
			assert.Empty(t, service.created, "a file becomes no task")
		})
	}
}
