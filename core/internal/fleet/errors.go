package fleet

import (
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrNameMissing reports a new host without a name.
	ErrNameMissing = localized.NewSentinel(clitext.HostFaultHostNameMissing, "a host needs a name")
	// ErrLocalReserved reports a new host that takes the name of this machine.
	ErrLocalReserved = localized.NewSentinel(clitext.HostFaultLocalHostReserved, "`local` is this machine and always exists: it cannot be registered")
	// ErrTargetDash reports an ssh target that ssh would read as an option.
	ErrTargetDash = localized.NewSentinel(clitext.HostFaultSSHTargetDash, "the ssh target must not start with a dash, or ssh would read it as an option")
	// ErrNoneRegistered reports a command about a host while none is registered.
	ErrNoneRegistered = localized.NewSentinel(clitext.HostFaultHostNoneRegistered, "name a host: none is registered yet, add one with `host add <name> --ssh <target> --workspace <path>`")
)

// TargetMissingError reports a new host without an ssh target.
type TargetMissingError struct {
	Name string
}

func (e *TargetMissingError) Error() string {
	return fmt.Sprintf("host %q needs an ssh target, e.g. --ssh me@%s", e.Name, e.Name)
}

// WorkspaceError reports a new host whose workspace is not an absolute path.
type WorkspaceError struct {
	Name      string
	Workspace string
}

func (e *WorkspaceError) Error() string {
	return fmt.Sprintf("host %q needs an absolute workspace path, got %q", e.Name, e.Workspace)
}

// ExistsError reports a new host whose name is taken.
type ExistsError struct {
	Name string
}

func (e *ExistsError) Error() string {
	return fmt.Sprintf("a host named %q already exists (remove it first, or run `host provision %s`)", e.Name, e.Name)
}

// Notice returns the notice that renders the refusal in the language of its reader.
func (e *ExistsError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeHostExists, Args: []contracts.Arg{contracts.Text("Name", e.Name)}}
}

// NameRequiredError reports that no host is named while several could be. Verb is the `host` command to complete, empty outside of one.
type NameRequiredError struct {
	Verb  string
	Known string
}

func (e *NameRequiredError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the sentence of the refusal in lang.
func (e *NameRequiredError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if e.Verb == "" {
		return messages.For(lang).Text(clitext.HostNameRequiredPlain, clitext.Params{clitext.ParamKnown: e.Known})
	}
	return messages.For(lang).Text(clitext.HostNameRequired, clitext.Params{"Verb": e.Verb, clitext.ParamKnown: e.Known})
}

// NotFoundError reports that no host is registered under Name.
type NotFoundError struct {
	Name  string
	Known string
}

func (e *NotFoundError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the sentence of the refusal in lang.
func (e *NotFoundError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if e.Known == "" {
		return messages.For(lang).Text(clitext.HostNotFoundNone, clitext.Params{clitext.ParamName: e.Name})
	}
	return messages.For(lang).Text(clitext.HostNotFound, clitext.Params{clitext.ParamName: e.Name, clitext.ParamKnown: e.Known})
}

// NotRegistered returns the refusal of a host called name that is not among hosts.
func NotRegistered(hosts []Host, name string) error {
	if name == "" {
		return NameRequired(hosts, "")
	}
	return &NotFoundError{Name: name, Known: namesOf(hosts)}
}

// NameRequired returns the refusal of the `host` command verb when nothing says which of hosts it is about.
func NameRequired(hosts []Host, verb string) error {
	if len(hosts) == 0 {
		return ErrNoneRegistered
	}
	return &NameRequiredError{Verb: verb, Known: namesOf(hosts)}
}

func namesOf(hosts []Host) string {
	names := make([]string, 0, len(hosts))
	for index := range hosts {
		names = append(names, hosts[index].Name)
	}
	return strings.Join(names, ", ")
}

// CarriesError reports a host that cannot be forgotten while sessions are placed on it.
type CarriesError struct {
	Name     string
	Sessions []string
}

func (e *CarriesError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the sentence of the refusal in lang, with the command that closes each session.
func (e *CarriesError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	commands := make([]string, 0, len(e.Sessions))
	for _, session := range e.Sessions {
		commands = append(commands, "  herrscher session close --name "+session)
	}
	return messages.For(lang).Text(clitext.HostCarries, clitext.Params{clitext.ParamName: e.Name, "Commands": strings.Join(commands, "\n")})
}
