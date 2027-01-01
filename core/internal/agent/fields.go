package agent

import "strings"

// The fields of a profile an operator sets one at a time.
const (
	FieldDescription     Field = descriptionFile
	FieldColor           Field = colorFile
	FieldAvatar          Field = avatarFile
	FieldLanguage        Field = languageFile
	FieldTags            Field = "tags"
	FieldModel           Field = modelFile
	FieldHost            Field = hostFile
	FieldAccount         Field = accountFile
	FieldAccountFallback Field = accountFallbackFile
	FieldVisibility      Field = visibilityFile
)

const (
	tagSeparator    = ","
	fallbackInherit = "inherit"
)

// Field names one field of an agent profile.
type Field string

// Set writes the field of an agent from the text an operator gave.
func (r *Roster) Set(name string, field Field, value string) error {
	store := r.needs.Store
	switch field {
	case FieldDescription:
		return store.SetDescription(name, value)
	case FieldColor:
		return store.SetColor(name, value)
	case FieldAvatar:
		return store.SetAvatar(name, value)
	case FieldLanguage:
		return store.SetLanguage(name, value)
	case FieldTags:
		return store.SetTags(name, splitTags(value))
	case FieldModel:
		return store.SetModel(name, value)
	case FieldHost:
		return r.setHost(name, value)
	case FieldAccount:
		return store.SetAccount(name, value)
	case FieldAccountFallback:
		return r.setFallback(name, strings.TrimSpace(value))
	case FieldVisibility:
		return r.setVisibility(name, value)
	}
	return &ProfileValueError{Field: string(field), Value: value}
}

func (r *Roster) setHost(name, value string) error {
	host := strings.TrimSpace(value)
	if host != "" && !r.needs.KnowsHost(host) {
		return &UnknownHostError{Host: host}
	}
	return r.needs.Store.SetHost(name, value)
}

func (r *Roster) setFallback(name, value string) error {
	if value == "" || value == fallbackInherit {
		return r.clearFallback(name, SwitchInherit)
	}
	switch ParseSwitch(value) {
	case SwitchOn:
		return r.needs.Store.SetAccountFallback(name, SwitchOn)
	case SwitchOff:
		return r.clearFallback(name, SwitchOff)
	case SwitchInherit, SwitchUnknown:
	}
	vendor, err := r.needs.FallbackVendor(value)
	if err != nil {
		return err
	}
	return r.needs.Store.SetFallbackModel(name, vendor, value)
}

func (r *Roster) clearFallback(name string, value Switch) error {
	if err := r.needs.Store.SetAccountFallback(name, value); err != nil {
		return err
	}
	return r.needs.Store.SetFallbackModel(name, "", "")
}

func (r *Roster) setVisibility(name, value string) error {
	visibility, err := ParseVisibility(value)
	if err != nil {
		return err
	}
	if org, limited := visibility.Organisation(); limited && !r.needs.OrgKnown(org) {
		return &UnknownOrganisationError{Name: org}
	}
	return r.needs.Store.SetVisibility(name, visibility)
}

func splitTags(text string) []string {
	var tags []string
	for part := range strings.SplitSeq(text, tagSeparator) {
		if tag := strings.TrimSpace(part); tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}
