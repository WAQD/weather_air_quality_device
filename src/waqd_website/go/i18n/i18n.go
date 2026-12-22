// Package i18n provides localized strings for the website backend,
// mirroring the Python Translation class (waqd/components/translation.py)
// which loads the split locale files locales/{en,de,hu}.json.
package i18n

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// localeFile maps language codes to locale file names, mirroring the
// Python locale_map in Translation.get_localized_string.
var localeFile = map[string]string{
	"en": "en.json",
	"de": "de.json",
	"hu": "hu.json",
}

// Translation loads and caches locale JSON files from a directory.
// It is safe for concurrent use.
type Translation struct {
	mu        sync.RWMutex
	resources map[string]map[string]string
	dir       string
}

// NewTranslation creates a Translation reading locale files from dir
// (expected to contain en.json, de.json, hu.json).
func NewTranslation(dir string) *Translation {
	return &Translation{
		resources: make(map[string]map[string]string),
		dir:       dir,
	}
}

// GetLocalizedString returns the translation for key in the given language.
// Mirrors the Python behavior: unknown language falls back to en.json, and
// a missing key returns the empty string.
func (t *Translation) GetLocalizedString(key, lang string) string {
	file, ok := localeFile[lang]
	if !ok {
		file = localeFile["en"]
	}

	t.mu.RLock()
	messages, loaded := t.resources[file]
	t.mu.RUnlock()

	if !loaded {
		data, err := os.ReadFile(filepath.Join(t.dir, file))
		if err != nil {
			return ""
		}
		messages = make(map[string]string)
		if err := json.Unmarshal(data, &messages); err != nil {
			return ""
		}
		t.mu.Lock()
		t.resources[file] = messages
		t.mu.Unlock()
	}

	return messages[key]
}

// WeatherCondition returns the localized display string for a weather
// condition, mirroring the Python widget_routes.py lookup order:
// first "weather_<wid>" (numeric weather code), then "weather_<main>"
// (category name), falling back to the raw main category if neither
// key exists.
func (t *Translation) WeatherCondition(wid int, main, lang string) string {
	if condition := t.GetLocalizedString(fmt.Sprintf("weather_%d", wid), lang); condition != "" {
		return condition
	}
	if main != "" {
		if condition := t.GetLocalizedString("weather_"+main, lang); condition != "" {
			return condition
		}
		return main
	}
	return ""
}
