package forgeport

// Family returns the kind of the only forge plugin registered, or the empty string when there is none or several.
func Family() string {
	plugin, ok := soleForge()
	if !ok {
		return ""
	}
	return plugin.Manifest.Kind
}
