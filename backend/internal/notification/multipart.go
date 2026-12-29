package notification

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Budget JSON-escaped bytes, leaving room for headers, robot keywords,
// signatures and platform envelopes within an 18 KiB request body.
const messageTextBudget = 12000
const maxPayloadBytes = 18 * 1024

// SplitMessage preserves every character and prefers section boundaries
// (`\n---\n` / Markdown headings), then paragraph boundaries (`\n\n`), then
// line boundaries (`\n`), so multi-part messages on DingTalk and Feishu do not
// slice cards or scenarios in half.
func SplitMessage(message Message) []Message {
	remaining := message.Text
	parts := []Message{}
	for len(remaining) > 0 {
		size, end := 0, 0
		lastSectionBreak, lastParagraphBreak, lastLineBreak := 0, 0, 0
		for index, r := range remaining {
			encoded, _ := json.Marshal(string(r))
			cost := len(encoded) - 2
			if size+cost > messageTextBudget {
				break
			}
			size += cost
			_, width := utf8.DecodeRuneInString(remaining[index:])
			next := index + width
			end = next
			if r == '\n' {
				lastLineBreak = next
				rest := remaining[next:]
				if strings.HasPrefix(rest, "\n") {
					lastParagraphBreak = next + 1
				}
				if strings.HasPrefix(rest, "---\n") ||
					strings.HasPrefix(rest, "#### ") ||
					strings.HasPrefix(rest, "### ") ||
					strings.HasPrefix(rest, "## ") {
					lastSectionBreak = next
				}
			}
		}
		if end < len(remaining) {
			switch {
			case lastSectionBreak > end/3 && lastSectionBreak <= end:
				end = lastSectionBreak
			case lastParagraphBreak > end/2 && lastParagraphBreak <= end:
				end = lastParagraphBreak
			case lastLineBreak > end/2:
				end = lastLineBreak
			}
		}
		parts = append(parts, Message{Title: message.Title, Text: remaining[:end]})
		remaining = remaining[end:]
	}
	if len(parts) == 0 {
		return []Message{message}
	}
	if len(parts) > 1 {
		for i := range parts {
			parts[i].Title = fmt.Sprintf("%s（%d/%d）", strings.TrimSpace(clip(message.Title, 70)), i+1, len(parts))
		}
	}
	return parts
}
