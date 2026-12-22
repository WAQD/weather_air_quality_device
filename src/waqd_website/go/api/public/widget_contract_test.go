package public

import (
	"encoding/json"
	"testing"
	"time"

	"waqd/waqd-website-go/weather"
)

// Mirrors the fields and types read by Android WidgetRefreshWorker and the
// minimum forecast conditions in WeatherWidgetProvider. It exercises the
// production response builder, not a second handwritten serializer.
func TestAndroidWidgetWeatherContract(t *testing.T) {
	current := &weather.Weather{
		Temp: 4.8, ApparentTemperature: 2.4, Main: "clouds", Icon: "wi-day-cloudy",
	}
	forecast := []weather.DailyWeather{
		{TempMin: 1, TempMax: 6, ApparentTemperatureMin: -1, ApparentTemperatureMax: 4}, // today
		{
			Weather: weather.Weather{DateTime: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), Icon: "wi-day-rain"},
			TempMin: 0, TempMax: 5, ApparentTemperatureMin: -2, ApparentTemperatureMax: 3,
		},
		{
			Weather: weather.Weather{DateTime: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC), Icon: "wi-day-cloudy"},
			TempMin: 2, TempMax: 7, ApparentTemperatureMin: 0, ApparentTemperatureMax: 5,
		},
		{
			Weather: weather.Weather{DateTime: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), Icon: "wi-day-sunny"},
			TempMin: 3, TempMax: 8, ApparentTemperatureMin: 1, ApparentTemperatureMax: 6,
		},
	}

	response := buildWidgetWeatherResponse("Berlin", "Clouds", current, forecast, 1_800_000_000_000)
	body, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("marshal production widget response: %v", err)
	}

	// Parse the exact shape consumed by WidgetRefreshWorker's JSONObject calls.
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode widget response: %v", err)
	}
	assertJSONType(t, payload, "temp", "number")
	assertJSONType(t, payload, "apparent_temperature", "number")
	assertJSONType(t, payload, "locationName", "string")
	assertJSONType(t, payload, "main", "string")
	assertJSONType(t, payload, "icon", "string")
	assertJSONType(t, payload, "temp_min", "number")
	assertJSONType(t, payload, "temp_max", "number")
	assertJSONType(t, payload, "apparent_temperature_min", "number")
	assertJSONType(t, payload, "apparent_temperature_max", "number")
	assertJSONType(t, payload, "updateTime", "number")
	assertJSONType(t, payload, "widget_style", "string")
	assertJSONType(t, payload, "forecast_3_days", "array")

	var style, location, main string
	_ = json.Unmarshal(payload["widget_style"], &style)
	_ = json.Unmarshal(payload["locationName"], &location)
	_ = json.Unmarshal(payload["main"], &main)
	if style != "forecast" {
		t.Errorf("widget_style = %q; Android forecast layout expects \"forecast\"", style)
	}
	if location != "Berlin" || main != "Clouds" {
		t.Errorf("location/main = %q/%q; want Berlin/Clouds", location, main)
	}

	var days []map[string]json.RawMessage
	if err := json.Unmarshal(payload["forecast_3_days"], &days); err != nil {
		t.Fatalf("decode forecast_3_days: %v", err)
	}
	if len(days) != 3 {
		t.Fatalf("Android hides forecast unless forecast_3_days has 3 entries; got %d: %s", len(days), payload["forecast_3_days"])
	}
	wantDays := []string{"wed", "thu", "fri"}
	for i, day := range days {
		for _, key := range []string{"day", "icon", "temp_min", "temp_max", "apparent_temperature_min", "apparent_temperature_max"} {
			if _, ok := day[key]; !ok {
				t.Errorf("forecast_3_days[%d] missing Android-required %q: %s", i, key, payload["forecast_3_days"])
			}
		}
		var got string
		if err := json.Unmarshal(day["day"], &got); err != nil || got != wantDays[i] {
			t.Errorf("forecast_3_days[%d].day = %q (err %v), want %q", i, got, err, wantDays[i])
		}
	}
}

func assertJSONType(t *testing.T, object map[string]json.RawMessage, key, want string) {
	t.Helper()
	raw, ok := object[key]
	if !ok {
		t.Errorf("Android payload field %q missing", key)
		return
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Errorf("field %q is invalid JSON: %v", key, err)
		return
	}
	valid := false
	switch want {
	case "string":
		_, valid = value.(string)
	case "number":
		_, valid = value.(float64)
	case "array":
		_, valid = value.([]any)
	}
	if !valid {
		t.Errorf("field %q has type %T, want %s", key, value, want)
	}
}
