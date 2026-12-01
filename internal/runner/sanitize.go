package runner

import (
	"regexp"
	"strings"
)

// TelegramMaxMessageRunes is the hard Telegram Bot API limit for a single text message.
const TelegramMaxMessageRunes = 4096

var (
	// ansiCSI matches CSI sequences such as color codes and cursor movement: ESC [ ... final_byte
	ansiCSI = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	// ansiOSC matches OSC sequences such as window titles/hyperlinks: ESC ] ... (BEL | ESC \)
	ansiOSC = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	// ansiTwoByte matches 2-byte ESC sequences (e.g., ESC c, ESC 7, ESC 8)
	ansiTwoByte = regexp.MustCompile(`\x1b[@-Z\\-_]`)
)

// StripANSI removes terminal ANSI escape sequences (colors, cursor control, OSC)
// and normalizes line endings to clean LF text suitable for Telegram.
func StripANSI(input string) string {
	s := ansiOSC.ReplaceAllString(input, "")
	s = ansiCSI.ReplaceAllString(s, "")
	s = ansiTwoByte.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "")
	return s
}

// ChunkText splits text into chunks of at most maxRunes Unicode runes.
// When splitting, it prefers breaking at a newline within the second half of the
// window to preserve line readability.
func ChunkText(text string, maxRunes int) []string {
	if maxRunes <= 0 {
		maxRunes = TelegramMaxMessageRunes
	}
	if text == "" {
		return nil
	}

	runes := []rune(text)
	if len(runes) <= maxRunes {
		return []string{text}
	}

	var chunks []string
	for len(runes) > 0 {
		if len(runes) <= maxRunes {
			chunks = append(chunks, string(runes))
			break
		}

		splitAt := maxRunes
		// Prefer splitting at the last newline in the second half of the chunk.
		half := maxRunes / 2
		for i := maxRunes - 1; i >= half; i-- {
			if runes[i] == '\n' {
				splitAt = i + 1
				break
			}
		}

		chunks = append(chunks, string(runes[:splitAt]))
		runes = runes[splitAt:]
	}
	return chunks
}
