package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// desktopText is what the shell itself says, outside the web panel: the
// tray menu and the update dialogs. To add a language, add its messages
// here and to the panel's locales; a missing message reads English.
// What the shell itself says, outside the web panel: the tray menu, the
// update dialogs and the startup page. One file per language in locales;
// to add a language, add its file there. A missing message reads English.
//
//go:embed locales/*.json
var localeFiles embed.FS

var desktopText = loadDesktopText()

func loadDesktopText() map[string]map[string]string {
	entries, err := localeFiles.ReadDir("locales")
	if err != nil {
		panic(err) // embedded at build time
	}
	text := map[string]map[string]string{}
	for _, entry := range entries {
		raw, err := localeFiles.ReadFile("locales/" + entry.Name())
		if err != nil {
			panic(err)
		}
		var messages map[string]string
		if err := json.Unmarshal(raw, &messages); err != nil {
			panic(fmt.Sprintf("locales/%s: %v", entry.Name(), err)) // TestDesktopTextComplete catches it first
		}
		text[strings.TrimSuffix(entry.Name(), ".json")] = messages
	}
	return text
}

// startupCopy is what the startup page says in each language, for the page
// to pick from before the panel has told the shell anything.
func startupCopy() string {
	copies := map[string]map[string]string{}
	for lang, messages := range desktopText {
		copies[lang] = map[string]string{}
		for key, value := range messages {
			if name, ok := strings.CutPrefix(key, "startup."); ok {
				copies[lang][name] = value
			}
		}
	}
	raw, _ := json.Marshal(copies) // strings only; JSON escapes <, so it cannot close the script
	return string(raw)
}

var (
	langMu      sync.Mutex
	currentLang = matchLanguage(systemLocale())
	// onLanguage runs after the language changes, so the tray relabels.
	onLanguage func()
)

// text is a message in the language shown, with {name} filled from pairs.
func text(key string, pairs ...string) string {
	langMu.Lock()
	lang := currentLang
	langMu.Unlock()
	s, ok := desktopText[lang][key]
	if !ok {
		s = desktopText["en"][key]
	}
	// As in the web panel, key#one is for a count of one.
	if one := desktopText[lang][key+"#one"]; one != "" && slices.Contains(pairs, "n") && pairs[slices.Index(pairs, "n")+1] == "1" {
		s = one
	}
	s = strings.ReplaceAll(s, "{product}", productName)
	for i := 0; i+1 < len(pairs); i += 2 {
		s = strings.ReplaceAll(s, "{"+pairs[i]+"}", pairs[i+1])
	}
	return s
}

var hantRegion = regexp.MustCompile(`[-_](hant|tw|hk|mo)\b`)

// matchLanguage maps a locale such as zh_Hant_TW or de-CH to a language
// the shell has, the same way the web panel does; English otherwise.
func matchLanguage(tag string) string {
	lower := strings.ToLower(strings.TrimSpace(tag))
	parts := strings.FieldsFunc(lower, func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	if len(parts) == 0 {
		return "en"
	}
	candidates := parts[:1]
	if strings.HasPrefix(lower, "zh") {
		candidates = []string{"zh"}
		if hantRegion.MatchString(lower) {
			candidates = []string{"zh-Hant", "zh"}
		}
	}
	for _, code := range candidates {
		if _, ok := desktopText[code]; ok {
			return code
		}
	}
	return "en"
}

// systemLocale is the person's language before the panel says which one
// they chose. Apps opened from the Dock or Start menu get no LANG.
func systemLocale() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" && v != "C" && v != "POSIX" {
			return v
		}
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output(); err == nil {
			return string(out)
		}
	}
	return windowsLocale()
}

// setLanguage takes the language the web panel shows.
func setLanguage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Lang string `json:"lang"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	lang := body.Lang
	if _, ok := desktopText[lang]; !ok {
		lang = matchLanguage(lang)
	}
	langMu.Lock()
	changed := lang != currentLang
	currentLang = lang
	hook := onLanguage
	langMu.Unlock()
	if changed && hook != nil {
		hook()
	}
	writeJSON(w, http.StatusOK, map[string]string{"lang": lang})
}
