// Package editjob keeps the checks of the texts drawn over a reel that internal/reel and internal/subtitles share: the top
// line (CheckTopbar) and the trainer's Instagram handle (CheckHandle).
//
// It was the contract between the app and the media worker of the product editor; the worker, its jobs and the Redis
// board were removed in W3.1 (the reels are edited by the Claude Code agents, /reel). What is left moves to the reel
// packages in W3.2.
package editjob

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxTopbarRunes is the longest text of the top line.
const maxTopbarRunes = 40

// ErrInvalidTopbar: a text of the top line that is longer than maxTopbarRunes or has a character that is not printable
// or is markup ({ } \ < >).
var ErrInvalidTopbar = errors.New("invalid top line text")

// CheckTopbar checks a text of the top line (REELS_TOPBAR_LEFT, REELS_TOPBAR_RIGHT): empty (nothing drawn), or at most
// 40 printable characters without { } \ < > (no line breaks, invisible characters or ASS markup reach the document).
func CheckTopbar(text string) error {
	if text == "" {
		return nil
	}

	bad := strings.ContainsFunc(text, func(r rune) bool {
		return !unicode.IsPrint(r) || strings.ContainsRune(`{}\<>`, r)
	})

	if bad || utf8.RuneCountInString(text) > maxTopbarRunes {
		return fmt.Errorf("top line text %q must be 1-%d printable characters without { } \\ < >: %w", text,
			maxTopbarRunes, ErrInvalidTopbar)
	}

	return nil
}

// handleRe is an Instagram handle as the subtitles accept it: «@», then 1–30 small letters, digits, dots and
// underscores. The subtitles draw only a handle that matches it, so nothing else reaches the ASS document.
var handleRe = regexp.MustCompile(`^@[a-z0-9._]{1,30}$`)

// ErrInvalidHandle: a handle that is not «@» and 1–30 small Latin letters, digits, dots and underscores.
var ErrInvalidHandle = errors.New("invalid instagram handle")

// CheckHandle checks an Instagram handle («@prokudina.ana»).
func CheckHandle(handle string) error {
	if !handleRe.MatchString(handle) {
		return fmt.Errorf("handle %q must be @ and 1-30 of a-z, 0-9, . and _: %w", handle, ErrInvalidHandle)
	}

	return nil
}
