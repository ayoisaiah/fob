package localize_test

import (
	"testing"

	"github.com/nicksnyder/go-i18n/v2/i18n"

	"github.com/ayoisaiah/fob/internal/localize"
)

func TestAllLocalesHaveRequiredMessages(t *testing.T) {
	t.Parallel()

	locales := []string{"en", "ar", "de", "es", "fr", "pt", "ru", "zh"}

	ids := []string{
		"app.usage",
		"help.usage.heading",
		"help.usage.text",
		"help.commands.heading",
		"help.options.heading",
		"help.env.heading",
		"help.env.pass",
		"help.env.new_pass",
		"help.env.backup_pass",
		"help.color.text",
		"help.learn_more.heading",
		"help.learn_more.text",
		"new.usage",
		"cmd.import.usage",
		"cmd.export.usage",
		"cmd.ls.usage",
		"cmd.vaults.usage",
		"cmd.mv.usage",
		"cmd.rm.usage",
		"cmd.passwd.usage",
		"flag.vault.usage",
		"flag.copy.usage",
		"flag.raw.usage",
		"flag.next.usage",
		"flag.min_validity.usage",
		"tui.help.move",
		"tui.help.top",
		"tui.help.bottom",
		"tui.help.search",
		"tui.help.copy",
		"tui.help.copy_quit",
		"tui.help.next",
		"tui.help.pin",
		"tui.help.pin_unpin",
		"tui.help.add",
		"tui.help.edit",
		"tui.help.lock",
		"tui.help.help",
		"tui.help.quit",
		"tui.help.clear_leave",
		"tui.header.vault",
		"tui.header.timer_30s",
		"tui.columns.issuer",
		"tui.columns.account",
		"tui.columns.code",
		"tui.columns.next",
		"tui.columns.ttl",
		"tui.group.pinned",
		"tui.group.matches",
		"tui.group.all",
		"tui.search.placeholder",
		"tui.detail.type",
		"tui.detail.period",
		"tui.detail.digits",
		"tui.detail.algorithm",
		"tui.detail.pin",
		"tui.detail.unpin",
		"tui.toast.generate_error",
		"tui.toast.clipboard_unavailable",
		"tui.toast.pin_error",
		"tui.toast.clipboard_clear_error",
		"tui.toast.coming_soon",
		"tui.lock.password_prompt",
		"tui.lock.hint",
		"tui.lock.open_error",
		"tui.lock.auth_error",
		"tui.edit.title",
		"tui.edit.issuer_placeholder",
		"tui.edit.account_placeholder",
		"tui.edit.secret_placeholder",
		"tui.edit.issuer_empty",
		"tui.edit.period_invalid",
		"tui.edit.show",
		"tui.edit.hide",
		"tui.edit.otp_settings",
		"tui.edit.otp_warning",
		"tui.edit.issuer",
		"tui.edit.account",
		"tui.edit.secret",
		"tui.edit.algorithm",
		"tui.edit.digits",
		"tui.edit.period",
		"tui.edit.select",
		"tui.edit.save",
		"tui.edit.cancel",
		"tui.edit.confirm_sensitive",
	}

	const (
		testIssuer = "GitHub"
		keySeconds = "Seconds"
	)

	for _, lang := range locales {
		loc := localize.NewLocalizer(lang)

		for _, id := range ids {
			got, err := loc.Localize(&i18n.LocalizeConfig{MessageID: id})
			if err != nil || got == "" {
				t.Errorf("locale %q missing or empty message %q: %v", lang, id, err)
			}
		}

		for _, tc := range []struct {
			data map[string]any
			id   string
		}{
			{id: "tui.toast.copied", data: map[string]any{"Issuer": testIssuer}},
			{id: "tui.toast.copied_clear", data: map[string]any{"Issuer": testIssuer, "Delay": "60s"}},
			{id: "tui.toast.waiting_next", data: map[string]any{keySeconds: 3}},
			{id: "tui.status.seconds_left", data: map[string]any{keySeconds: 15}},
			{id: "tui.status.no_match", data: map[string]any{"Query": `"git"`}},
			{id: "tui.status.no_authenticators", data: map[string]any{"Cmd": "fob new"}},
			{id: "tui.header.accounts", data: map[string]any{"Total": 3, "Pinned": 1}},
			{id: "tui.detail.next", data: map[string]any{"Code": "123 456"}},
			{id: "tui.detail.actions", data: map[string]any{"Copy": "copy", "Next": "copy next", "Pin": "pin"}},
			{id: "tui.lock.status_min", data: map[string]any{"Minutes": 5}},
			{id: "tui.lock.status_sec", data: map[string]any{keySeconds: 30}},
			{id: "tui.lock.title", data: map[string]any{"Vault": "default"}},
			{id: "tui.edit.duplicate_label", data: map[string]any{"Label": testIssuer}},
			{id: "tui.edit.duplicate_secret", data: map[string]any{"Label": testIssuer}},
		} {
			got, err := loc.Localize(&i18n.LocalizeConfig{
				MessageID:    tc.id,
				TemplateData: tc.data,
			})
			if err != nil || got == "" {
				t.Errorf("locale %q failed template %q: %v", lang, tc.id, err)
			}
		}
	}
}
