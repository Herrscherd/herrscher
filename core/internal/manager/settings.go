package manager

import (
	"context"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/language"
)

func (h *Handler) setHomeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	channelID, ok := input.Lookup("channel")
	if !ok || channelID == "" {
		return contracts.Result{}, h.localized(ErrMissingChannel, clitext.HostErrMissingChannel)
	}
	if h.d == nil {
		return contracts.Result{}, h.localized(ErrNoChannelAdmin, clitext.HostErrNoChannelAdmin)
	}
	kind, err := h.d.Kind(ctx, channelID)
	if err != nil {
		return contracts.Result{}, h.labelled("inspect channel", clitext.HostErrInspectChannel, err)
	}
	if kind != categoryKind && kind != forumKind {
		return contracts.Result{}, &ChannelKindError{Channel: channelID, Kind: kind, Need: "home must be a category or forum", Home: true}
	}
	if err := h.persisted(func() error { return h.st.SetHome(state.HomeRef{ID: channelID, Type: kind}) }); err != nil {
		return contracts.Result{}, h.labelled("persist", clitext.HostErrPersist, err)
	}
	return contracts.DataResult(h.text(clitext.HostHomeSet, clitext.Params{clitext.ParamChannel: h.d.ChannelRef(channelID), clitext.ParamKind: kind})), nil
}

func (h *Handler) setSourceRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	path, ok := input.Lookup("path")
	if !ok || path == "" {
		return contracts.Result{}, h.localized(ErrMissingPath, clitext.HostErrMissingPath)
	}
	if err := h.persisted(func() error { return h.st.SetSource(path) }); err != nil {
		return contracts.Result{}, h.labelled("persist", clitext.HostErrPersist, err)
	}
	return contracts.DataResult(h.text(clitext.HostSourceSet, clitext.Params{clitext.ParamPath: path})), nil
}

func (h *Handler) setLangRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	raw, _ := input.Lookup("lang")
	if raw == "" || raw == language.Auto {
		return h.resetLang()
	}
	lang, ok := operatorLangNamed(raw)
	if !ok {
		english := fmt.Sprintf("unsupported language %q, use %s", raw, clitext.Choices(language.Settings()).Text(i18n.English))
		return contracts.Result{}, localize(h.messages, h.currentLanguage(), english, clitext.HostErrUnsupportedLang, clitext.Params{clitext.ParamLang: raw, clitext.ParamChoices: clitext.Choices(language.Settings())}, ErrUnsupportedLang)
	}
	if err := h.persisted(func() error { return h.st.SetOperatorLang(raw) }); err != nil {
		return contracts.Result{}, h.labelled("persist", clitext.HostErrPersist, err)
	}
	h.changeLanguage(lang)
	return contracts.DataResult(h.text(clitext.HostLangSet, clitext.Params{clitext.ParamLang: raw})), nil
}

func (h *Handler) resetLang() (contracts.Result, error) {
	if err := h.persisted(func() error { return h.st.SetOperatorLang("") }); err != nil {
		return contracts.Result{}, h.labelled("persist", clitext.HostErrPersist, err)
	}
	h.changeLanguage(h.defaultLanguage())
	return contracts.DataResult(h.text(clitext.HostLangReset, clitext.Params{clitext.ParamLang: h.defaultLanguage().String()})), nil
}

func operatorLangNamed(name string) (i18n.Language, bool) {
	switch name {
	case "en":
		return i18n.English, true
	case "fr":
		return i18n.French, true
	}
	return 0, false
}

func (h *Handler) changeLanguage(lang i18n.Language) {
	h.SetLanguage(lang)
	if hook := h.languageHook(); hook != nil {
		hook(h.currentLanguage())
	}
}

func (h *Handler) languageHook() func(i18n.Language) {
	h.langMu.RLock()
	defer h.langMu.RUnlock()
	return h.onLanguage
}
