package main

import "testing"

func TestMatchLanguage(t *testing.T) {
	for tag, want := range map[string]string{
		"en_US.UTF-8": "en",
		"zh_CN":       "zh",
		"zh-Hans-CN":  "zh",
		// Until Traditional Chinese has its own messages, it reads Simplified.
		"zh_Hant_TW": "zh",
		"sw-KE":      "en",
		"":           "en",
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
			if messages[key] == "" {
				t.Errorf("%s lacks %q", lang, key)
			}
		}
	}
}
