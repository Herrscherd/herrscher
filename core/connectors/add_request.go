package connectors

import (
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const plainSettingPunctuation = "._/:@+=-"

var (
	// ErrNameMissing reports a call that names no instance.
	ErrNameMissing = localized.NewSentinel(clitext.HostFaultConnectorNameMissing, "name an instance (see the list verb of its family)")
	// ErrAddKind reports a request for an instance that names no kind.
	ErrAddKind = localized.NewSentinel(clitext.HostFaultConnectorAddKind, "add needs --kind")
	// ErrAddValue reports a setting that could not be written as is in the command the operator runs.
	ErrAddValue = localized.NewSentinel(clitext.HostFaultConnectorAddValue, "an add setting holds a character other than ASCII letters, digits and . _ / : @ + = -")
	// ErrAddFolder reports a folder that would close the block its message is written in.
	ErrAddFolder = localized.NewSentinel(clitext.HostFaultConnectorAddFolder, "an add folder holds a backquote")
	// ErrAddSetting reports a required setting the request leaves out.
	ErrAddSetting = localized.NewSentinel(clitext.HostFaultConnectorAddSetting, "add needs every setting that is not a secret and that its kind requires")
)

// AddForm is the text a session gives to ask for an instance. Settings holds the settings that are not secret, by their key.
type AddForm struct {
	Name     string
	Kind     string
	Folders  string
	Agents   string
	Settings map[string]string
	Default  bool
}

// AddSetting is one setting of a request, which is never a secret.
type AddSetting struct {
	Key   string
	Value string
}

// AddRequest is a form the connector accepts: Settings follow the order the connector declares them in, and Default asks for the connection to become the owner's default.
type AddRequest struct {
	Name     contracts.ConnectorName
	Kind     contracts.ConnectorKind
	Folders  []string
	Access   Access
	Settings []AddSetting
	Default  bool
}

// MissingSettingError names the required setting a request leaves out.
type MissingSettingError struct {
	Kind    string
	Setting string
}

func (e *MissingSettingError) Error() string {
	return "kind " + e.Kind + " needs --" + e.Setting
}

func (e *MissingSettingError) Unwrap() error { return ErrAddSetting }

// UnknownKindError names the kinds a connector declares, none of which is Value.
type UnknownKindError struct {
	Family string
	Value  string
	Known  []string
}

func (e *UnknownKindError) Error() string {
	return e.Family + " kind " + strconv.Quote(e.Value) + " is none of " + clitext.Choices(e.Known).Text(i18n.English)
}

// PlainSettings returns every setting of the kinds of connector that is not a secret, each key once.
func PlainSettings(connector *contracts.Connector) []contracts.ConnectorSetting {
	return settingsWhere(connector, func(setting contracts.ConnectorSetting) bool { return !setting.Secret })
}

// SecretSettings returns every secret setting of the kinds of connector, each key once.
func SecretSettings(connector *contracts.Connector) []contracts.ConnectorSetting {
	return settingsWhere(connector, func(setting contracts.ConnectorSetting) bool { return setting.Secret })
}

func settingsWhere(connector *contracts.Connector, wanted func(contracts.ConnectorSetting) bool) []contracts.ConnectorSetting {
	var settings []contracts.ConnectorSetting
	kinds := connector.Kinds()
	for index := range kinds {
		for _, setting := range kinds[index].Settings {
			if wanted(setting) && !declares(settings, setting.Key) {
				settings = append(settings, setting)
			}
		}
	}
	return settings
}

func declares(settings []contracts.ConnectorSetting, key string) bool {
	return slices.ContainsFunc(settings, func(setting contracts.ConnectorSetting) bool { return setting.Key == key })
}

func kindNames(connector *contracts.Connector) []string {
	kinds := connector.Kinds()
	names := make([]string, 0, len(kinds))
	for index := range kinds {
		names = append(names, kinds[index].Name)
	}
	return names
}

// ParseAdd reads form against the declaration of the connector.
func (s Service) ParseAdd(form AddForm) (AddRequest, error) {
	name := strings.TrimSpace(form.Name)
	if name == "" {
		return AddRequest{}, ErrNameMissing
	}
	request := AddRequest{Access: AccessNone, Default: form.Default}
	var err error
	if request.Name, err = contracts.ParseConnectorName(name); err != nil {
		return AddRequest{}, err
	}
	if request.Kind, err = s.requestedKind(form.Kind); err != nil {
		return AddRequest{}, err
	}
	if agents := strings.TrimSpace(form.Agents); agents != "" {
		if request.Access, err = ParseAccess(agents); err != nil {
			return AddRequest{}, err
		}
	}
	if strings.ContainsRune(form.Folders, '`') {
		return AddRequest{}, ErrAddFolder
	}
	if request.Folders, err = ParseFolders(form.Folders); err != nil {
		return AddRequest{}, err
	}
	if request.Settings, err = requestedSettings(s.connector, form.Settings); err != nil {
		return AddRequest{}, err
	}
	return request, request.requireSettings()
}

func (s Service) requestedKind(raw string) (contracts.ConnectorKind, error) {
	named := strings.TrimSpace(raw)
	if named == "" {
		return contracts.ConnectorKind{}, ErrAddKind
	}
	kind, known := s.Kind(named)
	if !known {
		return contracts.ConnectorKind{}, &UnknownKindError{Family: s.connector.Family(), Value: named, Known: kindNames(s.connector)}
	}
	return kind, nil
}

func requestedSettings(connector *contracts.Connector, given map[string]string) ([]AddSetting, error) {
	var settings []AddSetting
	for _, declared := range PlainSettings(connector) {
		value := strings.TrimSpace(given[declared.Key])
		if value == "" {
			continue
		}
		if strings.ContainsFunc(value, notPlain) {
			return nil, ErrAddValue
		}
		settings = append(settings, AddSetting{Key: declared.Key, Value: value})
	}
	return settings, nil
}

func notPlain(char rune) bool {
	plain := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || strings.ContainsRune(plainSettingPunctuation, char)
	return !plain
}

func (r AddRequest) requireSettings() error {
	for _, setting := range r.Kind.Settings {
		if setting.Secret || !setting.Required {
			continue
		}
		if !slices.ContainsFunc(r.Settings, func(given AddSetting) bool { return given.Key == setting.Key }) {
			return &MissingSettingError{Kind: r.Kind.Name, Setting: setting.Key}
		}
	}
	return nil
}

func (r AddRequest) instance() Instance {
	instance := Instance{Name: r.Name.String(), Kind: r.Kind.Name, Folders: r.Folders, Default: r.Access}
	for _, setting := range r.Settings {
		if !declares(r.Kind.Settings, setting.Key) {
			continue
		}
		if instance.Settings == nil {
			instance.Settings = make(map[string]string)
		}
		instance.Settings[setting.Key] = setting.Value
	}
	return instance
}

func (r AddRequest) interactive() bool {
	return r.Kind.Linked || r.Kind.SignIn == contracts.SignInOAuth
}
