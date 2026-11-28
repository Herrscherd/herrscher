package approval

import (
	"path"
	"slices"
	"strings"
)

// RequiresHuman reports whether req is a Bash command that may administer herrscher's devices or roles, which only a
// person may decide. It is a coarse heuristic barrier, not a security boundary: an agent runs under the same user as
// the daemon. It over-blocks on purpose: a command naming herrscher with a device, role or xargs word needs a person,
// and so does a command holding a decoder together with a word that evaluates its input.
func RequiresHuman(req Request) bool {
	if CanonicalTool(req.Tool) != toolBash {
		return false
	}
	letters := lettersOnly(req.Subject)
	names := strings.Contains(letters, "herr") || strings.Contains(letters, "scher") || namesHerrscherByGlob(req.Subject)
	verbs := strings.Contains(letters, "device") || strings.Contains(letters, "role") || strings.Contains(letters, "xargs")
	if names && verbs {
		return true
	}
	return runsDecodedCode(req.Subject)
}

func lettersOnly(command string) string {
	var letters strings.Builder
	for _, char := range strings.ToLower(command) {
		if char >= 'a' && char <= 'z' {
			letters.WriteRune(char)
		}
	}
	return letters.String()
}

func namesHerrscherByGlob(command string) bool {
	unquoted := strings.NewReplacer(`\`, "", `"`, "", `'`, "", "`", "").Replace(command)
	for _, field := range strings.Fields(unquoted) {
		if !strings.ContainsAny(field, "*?[") {
			continue
		}
		segment := field[strings.LastIndex(field, "/")+1:]
		if matched, err := path.Match(segment, "herrscher"); err == nil && matched {
			return true
		}
	}
	return false
}

func tokenize(command string) []string {
	spaced := strings.NewReplacer(
		"\n", " ; ",
		"|", " | ", "&", " & ", ";", " ; ", "(", " ( ", ")", " ) ",
		"{", " { ", "}", " } ", "<", " < ", ">", " > ", "`", " ` ",
		`"`, "", "'", "", `\`, "",
	).Replace(command)
	return strings.Fields(spaced)
}

func runsDecodedCode(command string) bool {
	tokens := tokenize(command)
	return hasDecoder(command, tokens) && hasEvaluator(command, tokens)
}

func hasEvaluator(command string, tokens []string) bool {
	for idx, token := range tokens {
		if isOperator(token) {
			continue
		}
		if isEvaluatorName(tokens, idx) || isAwkCallingSystem(command, commandName(token)) {
			return true
		}
	}
	return false
}

func isEvaluatorName(tokens []string, idx int) bool {
	name := commandName(tokens[idx])
	if name == "." {
		return idx == 0 || opensCommand(tokens[idx-1])
	}
	return isInterpreter(name) || isExpandedCommand(tokens, idx)
}

func isExpandedCommand(tokens []string, idx int) bool {
	return strings.HasPrefix(tokens[idx], "$") && inCommandPosition(tokens, idx)
}

func inCommandPosition(tokens []string, idx int) bool {
	if idx == 0 {
		return true
	}
	previous := tokens[idx-1]
	return opensCommand(previous) && previous != "<" && previous != ">"
}

func isOperator(token string) bool {
	switch token {
	case "|", "&", ";", "(", ")", "{", "}", "<", ">", "`":
		return true
	}
	return false
}

func opensCommand(token string) bool {
	switch token {
	case "then", "do", "else", "!":
		return true
	}
	return isOperator(token)
}

func commandName(token string) string {
	return strings.ToLower(path.Base(token))
}

func isInterpreter(name string) bool {
	switch name {
	case "sh", "bash", "dash", "zsh", "ksh", "mksh", "ash", "fish", "busybox", "eval", "source",
		"perl", "ruby", "node", "nodejs", "deno", "bun", "php", "lua", "tclsh", "osascript", "pwsh", "powershell":
		return true
	}
	version, isPython := strings.CutPrefix(name, "python")
	return isPython && strings.Trim(version, "0123456789.") == ""
}

func isAwkCallingSystem(command, name string) bool {
	switch name {
	case "awk", "gawk", "mawk", "nawk":
		return strings.Contains(strings.Join(strings.Fields(command), ""), "system(")
	}
	return false
}

func hasDecoder(command string, tokens []string) bool {
	return strings.Contains(command, "$'") ||
		hasDecodingWord(tokens) ||
		hasEchoEscapes(tokens) ||
		hasPrintfEscape(command, tokens)
}

func hasDecodingWord(tokens []string) bool {
	for _, token := range tokens {
		if isOperator(token) {
			continue
		}
		if slices.ContainsFunc(strings.Split(commandName(token), "."), isDecoderName) {
			return true
		}
	}
	return false
}

func isDecoderName(name string) bool {
	switch name {
	case "base64", "base64_decode", "b64decode", "decode_base64", "base32", "xxd", "od", "uudecode", "zcat", "gunzip",
		"openssl", "rev", "atob", "unhexlify", "fromhex":
		return true
	}
	return false
}

func hasEchoEscapes(tokens []string) bool {
	for idx, token := range tokens {
		if commandName(token) == "echo" && optionsEnableEscapes(tokens[idx+1:]) {
			return true
		}
	}
	return false
}

func optionsEnableEscapes(args []string) bool {
	for _, arg := range args {
		if !isShortOptionGroup(arg) {
			return false
		}
		if strings.Contains(arg, "e") {
			return true
		}
	}
	return false
}

func isShortOptionGroup(arg string) bool {
	if !strings.HasPrefix(arg, "-") || strings.HasPrefix(arg, "--") || len(arg) < 2 {
		return false
	}
	return strings.Trim(strings.ToLower(arg[1:]), "abcdefghijklmnopqrstuvwxyz") == ""
}

func hasPrintfEscape(command string, tokens []string) bool {
	return slices.ContainsFunc(tokens, func(token string) bool { return commandName(token) == "printf" }) &&
		hasEscapeSequence(command)
}

func hasEscapeSequence(command string) bool {
	for idx := 0; idx+1 < len(command); idx++ {
		if command[idx] == '\\' && isEscapeIntroducer(command[idx+1]) {
			return true
		}
	}
	return false
}

func isEscapeIntroducer(char byte) bool {
	return char == 'x' || char >= '0' && char <= '7'
}
