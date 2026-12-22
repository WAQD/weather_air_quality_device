package weather

import (
	"encoding/json"
	"testing"
	"time"

	"waqd/waqd-website-go/service"
	weatherdata "waqd/waqd-website-go/weather"
)

// This contract mirrors useWebsiteWeather.ts and WeatherForecast.vue: the
// frontend reads payload.forecast as an array of ForecastData with snake_case
// fields. It catches server JSON regressions that leave current conditions
// visible while making the forecast disappear.
func TestWebsiteWeatherResponseForecastContract(t *testing.T) {
	loc := &weatherdata.Location{Name: "Berlin", Latitude: 52.52, Longitude: 13.405}
	payload := &service.WeatherPayload{
		CurrentWeather: &weatherdata.Weather{Main: "clouds", Temp: 4.5},
		Forecast: []weatherdata.DailyWeather{{
			Weather: weatherdata.Weather{
				Main: "rain", Temp: 3.0, Icon: "wi-day-rain",
				DateTime: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC),
			},
			TempMin: 1.0, TempMax: 5.0,
			TempNightMin: 1.0, TempNightMax: 4.0,
			ApparentTemperatureMin: -1.0, ApparentTemperatureMax: 3.0,
		}},
		WeatherModel: "best_match",
	}

	data, err := MarshalWebsiteWeatherResponse(payload, loc, false)
	if err != nil {
		t.Fatalf("marshal website weather response: %v", err)
	}

	var response struct {
		Forecast []map[string]json.RawMessage `json:"forecast"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		t.Fatalf("decode website weather response: %v\n%s", err, data)
	}
	if len(response.Forecast) != 1 {
		t.Fatalf("frontend expects a forecast array; got %d entries in %s", len(response.Forecast), data)
	}
	day := response.Forecast[0]
	for _, key := range []string{
		"main", "temp", "temp_min", "temp_max", "temp_night_min", "temp_night_max",
		"icon", "date_time", "wid", "wind_speed", "wind_deg", "sunrise", "sunset",
		"pressure", "humidity", "clouds", "apparent_temperature_min", "apparent_temperature_max",
	} {
		if _, ok := day[key]; !ok {
			t.Errorf("frontend ForecastData field %q missing from response: %s", key, data)
		}
	}
	var gotMain string
	if err := json.Unmarshal(day["main"], &gotMain); err != nil || gotMain != "rain" {
		t.Errorf("forecast main should be string rain, got %s (decode err %v)", day["main"], err)
	}
	var gotMin float64
	if err := json.Unmarshal(day["temp_min"], &gotMin); err != nil || gotMin != 1.0 {
		t.Errorf("forecast temp_min should be numeric 1, got %s (decode err %v)", day["temp_min"], err)
	}
	var gotDate string
	if err := json.Unmarshal(day["date_time"], &gotDate); err != nil || gotDate == "" {
		t.Errorf("forecast date_time should be a non-empty string, got %s (decode err %v)", day["date_time"], err)
	}
}
