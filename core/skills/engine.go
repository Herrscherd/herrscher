package skills

import (
	"maps"
	"regexp"
	"strings"

	"github.com/Herrscherd/herrscher/core/contextwindow"
)

var useMarker = regexp.MustCompile(`(?i)<\s*use-skill\s*>\s*([^<]+?)\s*<\s*/\s*use-skill\s*>`)

// Engine runs progressive disclosure for one session: it holds the discovered
// skills and the set the model has activated. Menu is injected every turn (cheap
// name+description lines); Expansions carries the full body of activated skills.
type Engine struct {
	roots  []string
	byName map[string]Skill
	order  []string
	active map[string]bool
	byPath map[string]Skill
	bodies map[string]string
	budget Budget
	hidden map[string]bool
}

// SetHidden names the skills the engine must not offer, and reloads the roots when the set changes. A hidden name loads nowhere, whatever copy of it a root holds.
func (e *Engine) SetHidden(hidden map[string]bool) {
	if maps.Equal(e.hidden, hidden) {
		return
	}
	e.hidden = hidden
	e.load()
}

// LimitMenu caps the menu at tokens. Zero leaves it unbounded, which is the default.
func (e *Engine) LimitMenu(tokens int) { e.budget.Menu = tokens }

// LimitExpansions caps the activated bodies at tokens. Zero leaves them unbounded, which is the default.
func (e *Engine) LimitExpansions(tokens int) { e.budget.Expansions = tokens }

// NewEngine discovers skills under roots and returns an engine over them. An
// engine with no skills is a valid no-op (empty Menu/Expansions).
func NewEngine(roots []string) *Engine {
	engine := &Engine{roots: roots, active: make(map[string]bool), bodies: make(map[string]string)}
	engine.load()
	return engine
}

func (e *Engine) load() {
	found, reread := discover(e.roots, e.byPath)
	e.byName = make(map[string]Skill)
	e.byPath = make(map[string]Skill, len(found))
	e.order = e.order[:0]
	for _, skill := range found {
		if e.hidden[skill.Name] {
			continue
		}
		e.byName[skill.Name] = skill
		e.byPath[skill.bodyPath] = skill
		e.order = append(e.order, skill.Name)
	}
	for _, p := range reread {
		delete(e.bodies, p)
	}
	for name := range e.bodies {
		if _, ok := e.byPath[name]; !ok {
			delete(e.bodies, name)
		}
	}
	for name := range e.active {
		if _, ok := e.byName[name]; !ok {
			delete(e.active, name)
		}
	}
}

// Refresh re-scans the roots so a SKILL.md added or edited mid-session is picked
// up without restarting the session. Already-activated skills stay active.
func (e *Engine) Refresh() { e.load() }

// Menu renders the activation instruction and one line per discovered skill. It
// returns "" when no skills exist so the caller injects nothing. Under a menu
// budget, active skills are always listed and the rest are ranked by their lexical
// relevance to message; the skills that do not fit are named by more.
func (e *Engine) Menu(message string, more func(hidden int, dirs []string) string) string {
	if len(e.order) == 0 {
		return ""
	}
	shown, hidden := e.selectMenu(message, more)
	return e.renderMenu(shown, hidden, more)
}

const (
	menuOpen  = "<skills data-only=\"true\">\n"
	menuIntro = "Skills available for this session. To use one, output the marker <use-skill>NAME</use-skill> in your reply; its full instructions arrive next turn.\n"
	menuClose = "</skills>"

	menuItemOpen  = "- "
	menuItemSep   = ": "
	menuItemClose = "\n"
)

func (e *Engine) renderMenu(shown map[string]bool, hidden int, more func(hidden int, dirs []string) string) string {
	var buf strings.Builder
	buf.WriteString(menuOpen)
	buf.WriteString(menuIntro)
	for _, name := range e.order {
		if !shown[name] {
			continue
		}
		buf.WriteString(e.menuLine(name))
	}
	if hidden > 0 {
		buf.WriteString(menuNotice(more(hidden, e.roots)))
	}
	buf.WriteString(menuClose)
	return buf.String()
}

func (e *Engine) menuSize(bodyBytes, hidden int, more func(hidden int, dirs []string) string) int {
	size := len(menuOpen) + len(menuIntro) + bodyBytes + len(menuClose)
	if hidden > 0 {
		size += len(menuNotice(more(hidden, e.roots)))
	}
	return size
}

func (e *Engine) menuLine(name string) string {
	return menuItemOpen + name + menuItemSep + e.byName[name].Description + menuItemClose
}

func (e *Engine) menuLineBytes(name string) int {
	return menuLineSize(name, e.byName[name].Description)
}

func menuLineSize(name, description string) int {
	return len(menuItemOpen) + len(name) + len(menuItemSep) + len(description) + len(menuItemClose)
}

func menuNotice(text string) string {
	return text + "\n"
}

// Detect activates every known skill named by a marker in reply and returns
// those names, in order of first appearance and without repeats. Unknown names
// are ignored and never returned: the caller records usage against what it gets
// back, and a name the engine does not know names nothing to record.
func (e *Engine) Detect(reply string) []string {
	var used []string
	seen := make(map[string]bool)
	for _, m := range useMarker.FindAllStringSubmatch(reply, -1) {
		name := strings.TrimSpace(m[1])
		if _, ok := e.byName[name]; !ok || seen[name] {
			continue
		}
		seen[name] = true
		e.active[name] = true
		used = append(used, name)
	}
	return used
}

// Strip removes activation markers from a reply so the marker (an internal
// model→engine signal) never reaches the human-visible message. Surrounding
// whitespace left by a removed marker is collapsed.
func (e *Engine) Strip(reply string) string {
	return strings.TrimSpace(useMarker.ReplaceAllString(reply, ""))
}

// Expansions returns the bodies of all active skills, each fenced with its name
// and absolute directory so the model can Read bundled files. A body that fails
// to load is skipped. Under an expansions budget the bodies share a token cap: a
// body that does not fit is cut at a line boundary and cut names
// the file to read in full. Returns "" when nothing is active.
func (e *Engine) Expansions(cut func(name, path string) string) string {
	var buf strings.Builder
	used := 0
	for _, name := range e.order {
		if !e.active[name] {
			continue
		}
		skill := e.byName[name]
		body, ok := e.body(skill)
		if !ok {
			continue
		}
		bodyTokens := BodyTokens(body)
		if e.budget.Expansions <= 0 || used+bodyTokens <= e.budget.Expansions {
			used += bodyTokens
			buf.WriteString(expansionBlock(skill, body, ""))
			continue
		}
		kept := contextwindow.CutTokens(body, e.budget.Expansions-used)
		used += BodyTokens(kept)
		buf.WriteString(expansionBlock(skill, kept, cut(name, skill.bodyPath)))
	}
	return buf.String()
}

func (e *Engine) body(skill Skill) (string, bool) {
	if body, ok := e.bodies[skill.bodyPath]; ok {
		return body, true
	}
	body, err := skill.Body()
	if err != nil {
		return "", false
	}
	e.bodies[skill.bodyPath] = body
	return body, true
}

func expansionBlock(skill Skill, body, notice string) string {
	var buf strings.Builder
	buf.WriteString("<skill name=\"")
	buf.WriteString(skill.Name)
	buf.WriteString("\" dir=\"")
	buf.WriteString(skill.Dir)
	buf.WriteString("\">\n")
	buf.WriteString(body)
	buf.WriteByte('\n')
	if notice != "" {
		buf.WriteString(notice)
		buf.WriteByte('\n')
	}
	buf.WriteString("</skill>\n")
	return buf.String()
}
