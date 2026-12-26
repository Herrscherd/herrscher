// Package mention sends a message that starts with the name of a child session to that child.
package mention

import (
	"context"
	"slices"
	"strings"
	"unicode"
)

const (
	mark        = "@"
	punctuation = ",:."
)

// Child is one session that a parent can mention, by its own name or by the name of its agent.
type Child struct {
	Name  string
	Agent string
}

// Route is where a message goes once the mention is taken out of its text.
type Route struct {
	Child string
	Text  string
}

// Resolver finds the child that text, written to parent, mentions; attached tells whether the message carries files.
type Resolver func(ctx context.Context, parent, text string, attached bool) (Route, bool, error)

// Access decides what the author of a message may reach.
type Access interface {
	Writes(ctx context.Context, child, text string) error
	Lists(ctx context.Context) bool
	Refused(ctx context.Context, child string, cause error) error
}

// Router resolves the mentions of messages.
type Router struct {
	children func(parent string) []Child
	access   Access
}

// New returns a Router over the children that children lists, limited to what access allows.
func New(children func(parent string) []Child, access Access) *Router {
	return &Router{children: children, access: access}
}

// Route is the Resolver of the router.
func (r *Router) Route(ctx context.Context, parent, text string, attached bool) (Route, bool, error) {
	candidates := candidatesOf(text)
	if len(candidates) == 0 {
		return Route{}, false, nil
	}
	children := r.children(parent)
	for _, mentioned := range candidates {
		if named := matching(children, mentioned.handle); len(named) > 0 {
			return r.routeTo(ctx, mentioned, named, attached)
		}
	}
	return Route{}, false, nil
}

func (r *Router) routeTo(ctx context.Context, mentioned candidate, named []string, attached bool) (Route, bool, error) {
	permitted, denied := r.split(ctx, named, mentioned.rest)
	switch {
	case len(permitted) > 1:
		return Route{}, false, &AmbiguousError{Handle: mentioned.handle, Children: permitted}
	case len(permitted) == 1 && mentioned.rest == "" && !attached:
		return Route{}, false, &EmptyError{Handle: mentioned.handle}
	case len(permitted) == 1:
		return Route{Child: permitted[0], Text: mentioned.rest}, true, nil
	case len(denied) > 0 && r.access.Lists(ctx):
		return Route{}, false, r.access.Refused(ctx, denied[0].child, denied[0].cause)
	}
	return Route{}, false, nil
}

type denial struct {
	child string
	cause error
}

func (r *Router) split(ctx context.Context, named []string, text string) ([]string, []denial) {
	var permitted []string
	var denied []denial
	for _, child := range named {
		if err := r.access.Writes(ctx, child, text); err != nil {
			denied = append(denied, denial{child: child, cause: err})
			continue
		}
		permitted = append(permitted, child)
	}
	return permitted, denied
}

type candidate struct {
	handle string
	rest   string
}

func candidatesOf(text string) []candidate {
	body, marked := strings.CutPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), mark)
	if !marked {
		return nil
	}
	end := strings.IndexFunc(body, unicode.IsSpace)
	if end < 0 {
		end = len(body)
	}
	word, tail := body[:end], body[end:]
	candidates := []candidate{{handle: word, rest: strings.TrimSpace(tail)}}
	if cut := strings.IndexAny(word, punctuation); cut > 0 {
		candidates = append(candidates, candidate{handle: word[:cut], rest: strings.TrimSpace(word[cut+1:] + tail)})
	}
	return slices.DeleteFunc(candidates, func(found candidate) bool { return found.handle == "" })
}

func matching(children []Child, handle string) []string {
	var names []string
	for _, child := range children {
		if child.Name == handle || child.Agent == handle {
			names = append(names, child.Name)
		}
	}
	return names
}
