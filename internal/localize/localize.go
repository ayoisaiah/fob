package localize

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

var (
	//go:embed all:i18n
	i18nFS    embed.FS
	bundle    *i18n.Bundle
	localizer *i18n.Localizer
)

// getMessagesLocale determines the effective locale for program messages
// by checking standard environment variables in the correct order.
func getMessagesLocale() string {
	if locale := os.Getenv("LC_ALL"); locale != "" {
		return locale
	}

	if locale := os.Getenv("LC_MESSAGES"); locale != "" {
		return locale
	}

	if locale := os.Getenv("LANG"); locale != "" {
		return locale
	}

	return ""
}

func activeLanguage() string {
	langEnv := getMessagesLocale()
	if langEnv == "" {
		return language.English.String()
	}

	lang, _, _ := strings.Cut(langEnv, ".")
	lang, _, _ = strings.Cut(lang, "@")
	lang, _, _ = strings.Cut(lang, "_")

	if lang == "" {
		return language.English.String()
	}

	return lang
}

func loadMessageFile(b *i18n.Bundle, lang string) error {
	_, err := b.LoadMessageFileFS(i18nFS, fmt.Sprintf("i18n/%s.toml", lang))
	return err
}

func init() {
	bundle = i18n.NewBundle(language.English)
	bundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)

	en := language.English.String()
	if err := loadMessageFile(bundle, en); err != nil {
		panic(err)
	}

	lang := activeLanguage()
	if lang != en {
		if err := loadMessageFile(bundle, lang); err != nil && !errors.Is(err, fs.ErrNotExist) {
			panic(err)
		}
	}

	localizer = i18n.NewLocalizer(bundle, lang)
}

func T(id string) string {
	return localizer.MustLocalize(&i18n.LocalizeConfig{
		MessageID: id,
	})
}

func Tf(id string, data map[string]any) string {
	return localizer.MustLocalize(&i18n.LocalizeConfig{
		MessageID:    id,
		TemplateData: data,
	})
}

// NewLocalizer returns a localizer for the given language tag.
func NewLocalizer(lang string) *i18n.Localizer {
	return i18n.NewLocalizer(bundle, lang)
}
