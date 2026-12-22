package weather

import (
	"encoding/json"
	"testing"
	"time"
)

func TestLocation_Validate(t *testing.T) {
	l := Location{}
	if err := l.Validate(); err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	l2, err := NewLocation("abc", "def", "ghi", "jkl", "mno", 0, 0, 0)
	if l2 == nil {
		t.Error("Expected location, got nil")
	}
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
}

func TestDailyWeatherJSONUsesFrontendForecastFieldNames(t *testing.T) {
	day := DailyWeather{
		Weather:                Weather{Main: "rain", Temp: 4.5},
		TempMin:                1.2,
		TempMax:                7.8,
		TempNightMin:           0.5,
		TempNightMax:           5.1,
		ApparentTemperatureMin: -1.0,
		ApparentTemperatureMax: 6.0,
	}

	data, err := json.Marshal(day)
	if err != nil {
		t.Fatalf("marshal DailyWeather: %v", err)
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal DailyWeather JSON: %v", err)
	}
	for _, key := range []string{
		"main", "temp", "temp_min", "temp_max", "temp_night_min", "temp_night_max",
		"date_time", "icon", "wid", "sunrise", "sunset", "apparent_temperature_min",
		"apparent_temperature_max",
	} {
		if _, ok := payload[key]; !ok {
			t.Errorf("frontend forecast field %q missing from JSON: %s", key, data)
		}
	}
}

func TestWeather(t *testing.T) {
	time := time.Now().UTC()
	time.Format("2006-01-02 15:04:05")
}

func TestIsDaytime(t *testing.T) {
	// sunrise 06:00, sunset 18:00 on 2024-06-15
	sunrise := time.Date(2024, 6, 15, 6, 0, 0, 0, time.UTC)
	sunset := time.Date(2024, 6, 15, 18, 0, 0, 0, time.UTC)

	noon := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	if !isDaytime(sunrise, sunset, &noon) {
		t.Error("expected noon to be daytime")
	}

	midnight := time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC)
	if isDaytime(sunrise, sunset, &midnight) {
		t.Error("expected midnight to be nighttime")
	}

	// Test the day-mismatch fix: sunrise/sunset on a different date
	// but same time-of-day should still work
	sunriseOtherDay := time.Date(2024, 6, 14, 6, 0, 0, 0, time.UTC) // day before
	sunsetOtherDay := time.Date(2024, 6, 16, 18, 0, 0, 0, time.UTC) // day after
	if !isDaytime(sunriseOtherDay, sunsetOtherDay, &noon) {
		t.Error("expected noon to be daytime even when sunrise/sunset are on different dates")
	}
}

func TestIsDaytimeNilDateTime(t *testing.T) {
	// When date_time is nil, should default to now (which is "now", so
	// we can't assert day/night, but we can assert it doesn't panic)
	sunrise := time.Date(2024, 6, 15, 6, 0, 0, 0, time.UTC)
	sunset := time.Date(2024, 6, 15, 18, 0, 0, 0, time.UTC)
	result := isDaytime(sunrise, sunset, nil)
	// Just verify it returns a bool without panicking
	_ = result
}

func TestBeaufortFromWindSpeed(t *testing.T) {
	tests := []struct {
		speed    float64
		expected Beaufort
	}{
		{0.3, Calm},
		{1.0, LightAir},
		{2.0, LightBreeze},
		{4.0, GentleBreeze},
		{6.0, ModerateBreeze},
		{9.0, FreshBreeze},
		{12.0, StrongBreeze},
		{15.0, HighWind},
		{19.0, Gale},
		{22.0, SevereGale},
		{26.0, Storm},
		{30.0, ViolentStorm},
		{35.0, Hurricane},
	}

	for _, tt := range tests {
		got := BeaufortFromWindSpeed(tt.speed)
		if got != tt.expected {
			t.Errorf("BeaufortFromWindSpeed(%f) = %d, want %d", tt.speed, got, tt.expected)
		}
	}
}

func TestWeatherQualityOrdering(t *testing.T) {
	// Higher is better; verify the ordering is monotonic
	if !(Tornado < Squall && Squall < Ash && Ash < Thunderstorm) {
		t.Error("expected Tornado < Squall < Ash < Thunderstorm")
	}
	if !(HeavyClouds < Clouds && Clouds < Clear) {
		t.Error("expected HeavyClouds < Clouds < Clear")
	}
	if !(Hail < Snow && Snow < FreezingRain && FreezingRain < Shower) {
		t.Error("expected Hail < Snow < FreezingRain < Shower")
	}
}

func TestDailyWeatherEmbedding(t *testing.T) {
	dw := DailyWeather{
		Weather: Weather{
			Main: "Clouds",
			Temp: 20.5,
		},
		TempMin: 15.0,
		TempMax: 25.0,
	}

	// Embedded fields should be accessible directly
	if dw.Temp != 20.5 {
		t.Errorf("expected promoted Temp 20.5, got %f", dw.Temp)
	}
	if dw.Main != "Clouds" {
		t.Errorf("expected promoted Main 'Clouds', got %s", dw.Main)
	}
	if dw.TempMin != 15.0 {
		t.Errorf("expected TempMin 15.0, got %f", dw.TempMin)
	}
}
