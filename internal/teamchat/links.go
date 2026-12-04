package teamchat

import (
	"strconv"
	"strings"
	"unicode/utf16"
)

// supergroupPrefix: a supergroup ID is -100<channel id>; its message links use the channel id.
const supergroupPrefix = "-100"

// utf16Len is the length of a text as Telegram counts it, in UTF-16 code units.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += max(utf16.RuneLen(r), 1)
	}

	return n
}

// messageLink is the link to a message of a private supergroup (https://t.me/c/<channel id>/<topic>/<message>);
// "" for a chat that is not a supergroup.
func messageLink(chatID, topicID, messageID int64) string {
	channel, ok := strings.CutPrefix(strconv.FormatInt(chatID, 10), supergroupPrefix)
	if !ok || channel == "" || messageID <= 0 {
		return ""
	}

	link := "https://t.me/c/" + channel + "/"
	if topicID > 0 {
		link += strconv.FormatInt(topicID, 10) + "/"
	}

	return link + strconv.FormatInt(messageID, 10)
}
