package agent

import "strings"

func isApprovalCommand(command, herrscherBin string) bool {
	if herrscherBin == "" {
		return false
	}
	words, ok := shellWords(command)
	if !ok || len(words) < 3 || len(words) > 4 {
		return false
	}
	if words[0] != herrscherBin || words[1] != approveWord || words[2] != hookWord {
		return false
	}
	return len(words) == 3 || words[3] == rtkFlagWord
}

const (
	singleQuote = '\''
	doubleQuote = '"'
	backslash   = '\\'
	space       = ' '
	dollar      = '$'
	backtick    = '`'
	newline     = '\n'
	escapedInDQ = "\"\\$`\n"
)

func shellWords(command string) ([]string, bool) {
	var words []string
	var word strings.Builder
	inWord := false
	flush := func() {
		if inWord {
			words = append(words, word.String())
			word.Reset()
			inWord = false
		}
	}
	for pos := 0; pos < len(command); pos++ {
		switch char := command[pos]; char {
		case singleQuote:
			end := strings.IndexByte(command[pos+1:], singleQuote)
			if end < 0 {
				return nil, false
			}
			word.WriteString(command[pos+1 : pos+1+end])
			pos += end + 1
			inWord = true
		case doubleQuote:
			inner, closing, ok := doubleQuoted(command, pos+1)
			if !ok {
				return nil, false
			}
			word.WriteString(inner)
			pos = closing
			inWord = true
		case backslash:
			if pos+1 >= len(command) {
				return nil, false
			}
			pos++
			word.WriteByte(command[pos])
			inWord = true
		case space:
			flush()
		case dollar, backtick:
			return nil, false
		default:
			word.WriteByte(char)
			inWord = true
		}
	}
	flush()
	return words, true
}

func doubleQuoted(command string, start int) (string, int, bool) {
	var out strings.Builder
	for pos := start; pos < len(command); pos++ {
		switch char := command[pos]; char {
		case doubleQuote:
			return out.String(), pos, true
		case backslash:
			if pos+1 >= len(command) {
				return "", 0, false
			}
			pos++
			if strings.IndexByte(escapedInDQ, command[pos]) < 0 {
				out.WriteByte(backslash)
			}
			out.WriteByte(command[pos])
		case dollar, backtick:
			return "", 0, false
		default:
			out.WriteByte(char)
		}
	}
	return "", 0, false
}
