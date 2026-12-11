package forgeport

const unnamedForge = "<forge>"

// Name returns the word that names the only forge plugin in a command line, its family, or a placeholder when there is none or several.
func Name() string {
	if family := Family(); family != "" {
		return family
	}
	return unnamedForge
}

// Family returns the kind of the only forge plugin registered, or the empty string when there is none or several.
func Family() string {
	plugin, ok := soleForge()
	if !ok {
		return ""
	}
	return plugin.Manifest.Kind
}
