package i18n

import (
	"os"
	"path/filepath"
	"testing"
)

func writeLocaleFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write %s: %v", name, err)
	}
}

func TestGetLocalizedString(t *testing.T) {
	dir := t.TempDir()
	writeLocaleFile(t, dir, "en.json", `{"weather_heavy_clouds": "Heavy clouds", "weather_3": "Overcast"}`)
	writeLocaleFile(t, dir, "de.json", `{"weather_heavy_clouds": "Stark bewölkt"}`)

	trans := NewTranslation(dir)

	if got := trans.GetLocalizedString("weather_heavy_clouds", "en"); got != "Heavy clouds" {
		t.Errorf("en: expected 'Heavy clouds', got %q", got)
	}
	if got := trans.GetLocalizedString("weather_heavy_clouds", "de"); got != "Stark bewölkt" {
		t.Errorf("de: expected 'Stark bewölkt', got %q", got)
	}
	// Unknown language falls back to en.json.
	if got := trans.GetLocalizedString("weather_heavy_clouds", "fr"); got != "Heavy clouds" {
		t.Errorf("fr fallback: expected 'Heavy clouds', got %q", got)
	}
	// Missing key returns empty string.
	if got := trans.GetLocalizedString("weather_nope", "en"); got != "" {
		t.Errorf("missing key: expected empty string, got %q", got)
	}
}

func TestWeatherConditionLookupOrder(t *testing.T) {
	dir := t.TempDir()
	writeLocaleFile(t, dir, "en.json", `{"weather_800": "Clear", "weather_clear": "Clear category"}`)

	trans := NewTranslation(dir)

	// wid lookup wins over main lookup.
	if got := trans.WeatherCondition(800, "clear", "en"); got != "Clear" {
		t.Errorf("expected 'Clear' (wid), got %q", got)
	}
	// No wid key → falls back to main key.
	if got := trans.WeatherCondition(999, "clear", "en"); got != "Clear category" {
		t.Errorf("expected 'Clear category' (main), got %q", got)
	}
	// Neither key → raw main category.
	if got := trans.WeatherCondition(999, "mystery", "en"); got != "mystery" {
		t.Errorf("expected raw 'mystery', got %q", got)
	}
}

func TestWeatherConditionMissingFiles(t *testing.T) {
	// No locale files at all: must not panic, returns raw main.
	trans := NewTranslation(t.TempDir())
	if got := trans.WeatherCondition(1, "clouds", "en"); got != "clouds" {
		t.Errorf("expected raw 'clouds', got %q", got)
	}
}
