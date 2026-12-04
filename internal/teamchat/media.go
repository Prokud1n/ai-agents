package teamchat

import (
	"context"

	"github.com/Prokud1n/ai-agents/internal/gateway"
)

// WantsMedia: the team chat downloads no file. The editing of videos in the chat is paused (the product editor was
// removed in W3.1, reels are edited by the Claude Code agents for now), voice messages and video notes are not
// processed on purpose, photos and audio files not yet: every file gets an honest answer without a download.
func (*Handler) WantsMedia(*gateway.Event) bool {
	return false
}

// handleMedia answers a file without storing it: a video (to any bot) — the editing is paused, send the source to
// the owner directly; a voice message or a video note — dictate the text; a photo or an audio file — not processed.
func (h *Handler) handleMedia(ctx context.Context, event *gateway.Event) error {
	h.log.InfoContext(ctx, "teamchat: file not accepted", "event", event)

	return h.reply(ctx, event.Target, event, mediaRefusal(event))
}

// mediaRefusal is the answer to a file of the event.
func mediaRefusal(event *gateway.Event) string {
	switch event.Media.Type {
	case gateway.VideoMediaType:
		return withCaptionNote(editingPausedText, event.Text)
	case gateway.VoiceMediaType, gateway.VideoNoteMediaType:
		return voiceText
	default:
		return mediaText(event.Media.Type, event.Text)
	}
}
