package main

import (
	"strings"
	"testing"
)

func TestMatchLanguage(t *testing.T) {
	for tag, want := range map[string]string{
		"en_US.UTF-8": "en",
		"zh_CN":       "zh",
		"zh-Hans-CN":  "zh",
		"zh_Hant_TW":  "zh-Hant",
		"zh-HK":       "zh-Hant",
		"ja_JP.UTF-8": "ja",
		"ko-KR":       "ko",
		"fr_BE":       "fr",
		"de_CH.UTF-8": "de",
		"sw-KE":       "en",
		"":            "en",
	} {
		if got := matchLanguage(tag); got != want {
			t.Errorf("matchLanguage(%q) = %q, want %q", tag, got, want)
		}
	}
}

// Every language says everything English does, or the tray mixes languages.
func TestDesktopTextComplete(t *testing.T) {
	for lang, messages := range desktopText {
		for key := range desktopText["en"] {
			if messages[key] == "" && !strings.Contains(key, "#") {
				t.Errorf("%s lacks %q", lang, key)
			}
		}
	}
}

// The startup page picks its words before the panel runs, so it carries
// every language's.
func TestStartupPageCarriesEveryLanguage(t *testing.T) {
	if strings.Contains(startupPage, "const copies = {}") {
		t.Fatal("startup copy was not filled in")
	}
	for lang, messages := range desktopText {
		if !strings.Contains(startupPage, messages["startup.starting"]) {
			t.Errorf("startup page lacks %s", lang)
		}
	}
}

func TestTextForACountOfOne(t *testing.T) {
	langMu.Lock()
	before := currentLang
	currentLang = "en"
	langMu.Unlock()
	t.Cleanup(func() { langMu.Lock(); currentLang = before; langMu.Unlock() })
	if one, two := text("quitTerminals", "n", "1"), text("quitTerminals", "n", "2"); strings.Contains(one, "terminals") || !strings.Contains(two, "2 terminals") {
		t.Errorf("%q, %q", one, two)
	}
}
