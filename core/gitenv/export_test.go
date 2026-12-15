package gitenv

import "context"

// NeutralisedSettingsOf returns the settings of dir that git reads after neutralisation, as key=value lines.
func NeutralisedSettingsOf(ctx context.Context, dir string) ([]string, error) {
	entries, err := listEntries(ctx, dir, nil)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, s := range neutralisedSettings(entries) {
		lines = append(lines, s.key+"="+s.value)
	}
	return lines, nil
}
