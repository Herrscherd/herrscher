package approval

import (
	"path"
	"slices"
	"strings"
)

const (
	headWords   = 2
	wordApprove = "approve"
	wordSet     = "set"
	wordAdd     = "add"
)

func hasGluedBackquote(command string) bool {
	for idx := range len(command) {
		if command[idx] != '`' {
			continue
		}
		if (idx > 0 && !isWordBreak(command[idx-1])) || (idx+1 < len(command) && !isWordBreak(command[idx+1])) {
			return true
		}
	}
	return false
}

func isWordBreak(char byte) bool {
	return strings.ContainsRune(" \t\r\n;&|()`", rune(char))
}

// RequiresHuman reports whether req is a Bash command that only a person may decide: one that may administer herrscher's devices, roles, MCP servers, approvals, session modes, trusted hosts, people or skills, holds a decoder, runs a program named by an expansion or a wrapper, or passes inline code taken from an expansion.
func RequiresHuman(req Request) bool {
	if CanonicalTool(req.Tool) != toolBash {
		return false
	}
	letters := lettersOnly(req.Subject)
	command := dropLiteralDollars(req.Subject)
	tokens := tokenize(command)
	names := strings.Contains(letters, "herr") || strings.Contains(letters, "scher") ||
		namesHerrscherByGlob(req.Subject) || namesARunningBinary(req.Subject)
	verbs := strings.Contains(letters, "xargs") || administersHerrscher(tokens)
	if names && (verbs || passesAnExpansionToHerrscher(tokens) || hasGluedBackquote(req.Subject)) {
		return true
	}
	return hasDecoder(command, tokens) || runsExpandedCommand(command, tokens)
}

func administersHerrscher(tokens []string) bool {
	for idx, token := range tokens {
		if !isHerrscherWord(token) || !runsAsCommand(tokens, idx) {
			continue
		}
		args := commandArgs(tokens[idx+1:])
		for pos := range args {
			if startsCommand(args, pos) && writesHerrscher(args[pos:]) {
				return true
			}
		}
	}
	return false
}

func isHerrscherWord(token string) bool {
	return matchesHerrscher(token) || isRunningBinary(token)
}

func runsAsCommand(tokens []string, idx int) bool {
	head := commandHead(tokens, idx)
	if head == idx {
		return true
	}
	name := commandName(tokens[head])
	return isWrapper(name) || isShellName(name) || name == "busybox" || pipesIntoShell(tokens, idx)
}

func commandHead(tokens []string, idx int) int {
	head := idx
	for head > 0 && !isBoundary(tokens[head-1]) {
		head--
	}
	for head < idx && isAssignment(tokens[head]) {
		head++
	}
	return head
}

func isBoundary(token string) bool {
	return isOperator(token) || opensCommand(token)
}

func pipesIntoShell(tokens []string, idx int) bool {
	end := idx + 1
	for end < len(tokens) && !isOperator(tokens[end]) {
		end++
	}
	if end+1 >= len(tokens) || tokens[end] != "|" {
		return false
	}
	next := end + 1
	if tokens[next] == "&" && next+1 < len(tokens) {
		next++
	}
	return isShellName(commandName(tokens[next]))
}

func isShellName(name string) bool {
	switch name {
	case "sh", "bash", "zsh", "dash", "ksh", "ash", "csh", "tcsh", "fish", "eval":
		return true
	}
	return false
}

func matchesHerrscher(token string) bool {
	matched, err := path.Match(commandName(token), "herrscher")
	return err == nil && matched
}

func startsCommand(args []string, pos int) bool {
	return pos == 0 || strings.HasPrefix(args[pos-1], "-")
}

func commandArgs(tokens []string) []string {
	if end := slices.IndexFunc(tokens, isOperator); end >= 0 {
		return tokens[:end]
	}
	return tokens
}

func writesHerrscher(args []string) bool {
	if len(args) < headWords {
		return false
	}
	family, verb := args[0], args[1]
	switch family {
	case wordApprove:
		return slices.Contains([]string{"mode", "allow", "rule"}, verb)
	case "session":
		return verb == "set-mode" || verb == "create" && hasFlag(args, "--approvals")
	case "config":
		return verb == wordSet && hasPrefixWord(args, "approvals.")
	case "host":
		return verb == "trust" || verb == wordSet && hasPrefixWord(args, "--allow-") || verb == wordAdd && hasFlag(args, "--host-key")
	case "person":
		return verb == wordAdd || verb == "link"
	case "vault":
		return slices.Contains([]string{wordSet, "rm", "rotate", "export"}, verb)
	case "skill":
		return verb == wordApprove
	case "role":
		return verb == "grant" || verb == "revoke"
	case "device":
		return slices.Contains([]string{"pair", wordApprove, "deny", "revoke"}, verb)
	case "mcp":
		return slices.Contains([]string{wordAdd, "remove", "restart", "import", "enable", "disable", "rule"}, verb)
	}
	return verb == "grant"
}

func hasFlag(args []string, flag string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		return arg == flag || strings.HasPrefix(arg, flag+"=")
	})
}

func hasPrefixWord(args []string, prefix string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		return strings.HasPrefix(arg, prefix)
	})
}

func namesARunningBinary(command string) bool {
	return slices.ContainsFunc(strings.Fields(command), isRunningBinary)
}

func isRunningBinary(field string) bool {
	letters := lettersOnly(field)
	return strings.Contains(field, "/") && strings.Contains(letters, "proc") && strings.Contains(letters, "exe")
}

func passesAnExpansionToHerrscher(tokens []string) bool {
	namesHerrscher, expands := false, false
	for _, token := range tokens {
		if isOperator(token) {
			namesHerrscher, expands = false, false
			continue
		}
		namesHerrscher = namesHerrscher || commandName(token) == "herrscher"
		expands = expands || containsExpansion(token) || strings.ContainsAny(token, "*?[")
		if namesHerrscher && expands {
			return true
		}
	}
	return false
}

func dropLiteralDollars(command string) string {
	var kept strings.Builder
	quote := rune(0)
	runes := []rune(command)
	for idx := 0; idx < len(runes); idx++ {
		char := runes[idx]
		switch {
		case char == '\\' && quote != '\'' && idx+1 < len(runes):
			kept.WriteRune(char)
			idx++
			kept.WriteRune(runes[idx])
			continue
		case char == '\'' || char == '"':
			quote = toggledQuote(quote, char)
		case char == '$' && isLiteralDollar(runes[idx+1:], quote):
			continue
		}
		kept.WriteRune(char)
	}
	return kept.String()
}

func toggledQuote(quote, char rune) rune {
	switch quote {
	case 0:
		return char
	case char:
		return 0
	}
	return quote
}

func isLiteralDollar(rest []rune, quote rune) bool {
	if len(rest) == 0 {
		return true
	}
	next := rest[0]
	if startsExpansion(next) {
		return false
	}
	if quote == 0 {
		return next != '\'' && next != '"'
	}
	return next != quote || !gluesToNextWord(rest[1:])
}

func gluesToNextWord(rest []rune) bool {
	return len(rest) > 0 && (startsExpansion(rest[0]) || rest[0] == '\'' || rest[0] == '"' || rest[0] == '\\')
}

func startsExpansion(char rune) bool {
	switch {
	case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9':
		return true
	}
	return strings.ContainsRune("_{([@*#?$!-", char)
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

func runsExpandedCommand(command string, tokens []string) bool {
	for idx := range tokens {
		if runsExpandedAt(command, tokens, idx) {
			return true
		}
	}
	return false
}

func runsExpandedAt(command string, tokens []string, idx int) bool {
	token := tokens[idx]
	if runsInlineCode(tokens, idx) || isFindCommandFlag(token) && expandsBeforeOperator(tokens[idx+1:]) {
		return true
	}
	if !inCommandPosition(tokens, idx) {
		return false
	}
	if containsExpansion(token) || strings.ContainsAny(token, "*?[],") {
		return true
	}
	name := commandName(token)
	return isWrapper(name) && expandsBeforeOperator(tokens[idx+1:]) || isCodeLoader(name) && containsExpansion(command)
}

func inCommandPosition(tokens []string, idx int) bool {
	for idx > 0 && isAssignment(tokens[idx-1]) {
		idx--
	}
	return idx == 0 || opensCommand(tokens[idx-1])
}

func isAssignment(token string) bool {
	return !isOperator(token) && strings.Contains(token, "=")
}

func opensCommand(token string) bool {
	switch token {
	case "then", "do", "else", "elif", "if", "while", "until", "exec", "coproc", "!":
		return true
	case "<", ">":
		return false
	}
	return isOperator(token)
}

func isOperator(token string) bool {
	switch token {
	case "|", "&", ";", "(", ")", "{", "}", "<", ">", "`":
		return true
	}
	return false
}

func containsExpansion(word string) bool {
	return strings.ContainsAny(word, "$`")
}

func expandsBeforeOperator(words []string) bool {
	for _, word := range words {
		if isOperator(word) {
			return false
		}
		if containsExpansion(word) {
			return true
		}
	}
	return false
}

func isWrapper(name string) bool {
	switch name {
	case "env", "nohup", "sudo", "doas", "exec", "time", "xargs", "nice", "ionice", "setsid", "flock", "timeout",
		"stdbuf", "command", "builtin", "watch", "chroot", "strace", "ltrace", "unbuffer", "runuser", "su", "parallel",
		"taskset", "chrt", "nsenter", "unshare", "firejail", "systemd-run", "script":
		return true
	}
	return false
}

func runsInlineCode(tokens []string, idx int) bool {
	word := tokens[idx]
	if !strings.HasPrefix(word, "-") {
		return false
	}
	if containsExpansion(word) {
		return true
	}
	return isInlineCodeFlag(word) && !isPlainFileTool(programOf(tokens, idx)) && expandsBeforeOperator(tokens[idx+1:])
}

func isInlineCodeFlag(word string) bool {
	lower := strings.ToLower(word)
	switch lower {
	case "--eval", "--print", "--command", "--exec", "--execute", "-command", "-encodedcommand":
		return true
	}
	if !isShortOptionGroup(word) {
		return false
	}
	return strings.ContainsAny(lower[len(lower)-1:], "cerp")
}

func isFindCommandFlag(word string) bool {
	switch word {
	case "-exec", "-execdir", "-ok", "-okdir":
		return true
	}
	return false
}

func programOf(tokens []string, idx int) string {
	for idx > 0 && !isOperator(tokens[idx-1]) {
		idx--
	}
	for idx < len(tokens) && isAssignment(tokens[idx]) {
		idx++
	}
	if idx >= len(tokens) {
		return ""
	}
	return commandName(tokens[idx])
}

func isPlainFileTool(name string) bool {
	switch name {
	case "mkdir", "cp", "mv", "rm", "ls", "ln", "chmod", "chown", "touch", "grep", "rg", "wc", "sort", "head", "tail",
		"cut", "diff", "du", "df", "stat":
		return true
	}
	return false
}

func isCodeLoader(name string) bool {
	switch name {
	case "eval", "source", ".":
		return true
	}
	return false
}

func commandName(token string) string {
	return strings.ToLower(path.Base(token))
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
		bare := strings.NewReplacer("[", "", "]", "", "*", "", "?", "").Replace(commandName(token))
		if slices.ContainsFunc(strings.FieldsFunc(bare, isNameSeparator), isDecoderName) {
			return true
		}
	}
	return false
}

func isNameSeparator(char rune) bool {
	return char == '.' || char == ','
}

func isDecoderName(name string) bool {
	switch name {
	case "base64", "base64_decode", "b64decode", "decode_base64", "base32", "a2b_base64", "a2b_hex", "codecs",
		"xxd", "od", "uudecode", "zcat", "gunzip", "gzip", "xz", "unxz", "xzcat", "lzma", "unlzma", "bzip2",
		"bunzip2", "bzcat", "zstd", "unzstd", "zstdcat", "lz4", "openssl", "rev", "atob", "unhexlify", "fromhex":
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
