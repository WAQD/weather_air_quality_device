package service

import (
	"testing"
	"time"

	"waqd/waqd-website-go/weather"
)

func TestEnsureForecastNotEmptySynthesizesToday(t *testing.T) {
	current := &weather.Weather{
		Main:                "clouds",
		Icon:                "wi-day-cloudy",
		DateTime:            time.Date(2026, 12, 22, 23, 55, 0, 0, time.UTC),
		Temp:                3.5,
		ApparentTemperature: 1.2,
	}

	forecast := ensureForecastNotEmpty(current, nil)

	if len(forecast) != 1 {
		t.Fatalf("expected 1 synthesized entry, got %d", len(forecast))
	}

	today := forecast[0]
	if !today.DateTime.Equal(current.DateTime) {
		t.Errorf("expected date_time %v, got %v", current.DateTime, today.DateTime)
	}
	if today.TempMin != 3.5 || today.TempMax != 3.5 {
		t.Errorf("expected temp min/max 3.5/3.5, got %f/%f", today.TempMin, today.TempMax)
	}
	if today.TempNightMin != 3.5 || today.TempNightMax != 3.5 {
		t.Errorf("expected night temp min/max 3.5/3.5, got %f/%f", today.TempNightMin, today.TempNightMax)
	}
	if today.ApparentTemperatureMin != 1.2 || today.ApparentTemperatureMax != 1.2 {
		t.Errorf("expected apparent min/max 1.2/1.2, got %f/%f",
			today.ApparentTemperatureMin, today.ApparentTemperatureMax)
	}
	if today.Main != "clouds" || today.Icon != "wi-day-cloudy" {
		t.Errorf("expected main/icon copied from current weather, got %q/%q", today.Main, today.Icon)
	}
}

func TestEnsureForecastNotEmptyKeepsExistingForecast(t *testing.T) {
	current := &weather.Weather{Temp: 3.5, ApparentTemperature: 1.2}
	existing := []weather.DailyWeather{
		{TempMin: 1.0, TempMax: 5.0},
		{TempMin: 0.5, TempMax: 4.0},
	}

	forecast := ensureForecastNotEmpty(current, existing)

	if len(forecast) != 2 {
		t.Fatalf("expected existing forecast untouched (2 entries), got %d", len(forecast))
	}
	if forecast[0].TempMax != 5.0 || forecast[1].TempMax != 4.0 {
		t.Errorf("existing forecast was modified: %+v", forecast)
	}
}

func TestEnsureForecastNotEmptyNilCurrent(t *testing.T) {
	// No current weather and no forecast: nothing can be synthesized,
	// the empty list must be returned as-is (no panic).
	forecast := ensureForecastNotEmpty(nil, nil)
	if len(forecast) != 0 {
		t.Fatalf("expected empty forecast, got %d entries", len(forecast))
	}
}
