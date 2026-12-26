package weather

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// OpenMeteo is a stateless client for the Open-Meteo forecast and geocoding
// APIs. All caching is the responsibility of the caller (weather service),
// so this type holds no cache state and no fetch-rate knobs.
type OpenMeteo struct {
	Longitude float64
	Latitude  float64
	Model     string // optional; empty means Open-Meteo's best_match default
	client    *http.Client
}

// NewOpenMeteo creates a client for the given coordinates.
func NewOpenMeteo(longitude, latitude float64, model string) *OpenMeteo {
	return &OpenMeteo{
		Longitude: longitude,
		Latitude:  latitude,
		Model:     model,
		client:    &http.Client{Timeout: 5 * time.Second},
	}
}

// parseISOTime parses an Open-Meteo ISO timestamp. Open-Meteo with
// timezone=auto returns naive local wall-clock times, but the format
// varies by block: daily times are date-only ("2026-12-22"), current and
// hourly times include a time component ("2026-12-22T21:30").
//
// NOTE: time.Parse without a zone assigns UTC, so the returned time carries
// a UTC location even though its wall-clock fields are location-local. This
// is intentional: the wall clock must survive into the JSON payload for the
// frontend to display as-is (see the TIMEZONE CONTRACT on Weather in
// base_types.go). Do not "fix" this by attaching the real zone here without
// also updating the frontend contract.
func parseISOTime(s string) (time.Time, error) {
	for _, layout := range []string{
		"2006-01-02T15:04",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse ISO time %q", s)
}

// locationLocalNow returns the current time in the location's local wall clock,
// derived from the utc_offset_seconds field in the API response.
func locationLocalNow(offsetSeconds int) time.Time {
	return time.Now().UTC().Add(time.Duration(offsetSeconds) * time.Second)
}

// --- public API (implements WeatherProvider) ---

func (o *OpenMeteo) GetCurrentWeather() (*Weather, error) {
	resp, err := o.fetchForecast()
	if err != nil {
		return nil, err
	}
	return o.parseCurrentWeather(resp)
}

func (o *OpenMeteo) Get7DayForecast() ([]DailyWeather, error) {
	resp, err := o.fetchForecast()
	if err != nil {
		return nil, err
	}
	return o.parseDailyForecast(resp)
}

func (o *OpenMeteo) GetHourlyForecast(day int) ([]Weather, error) {
	if day < 0 || day > 6 {
		return nil, fmt.Errorf("day index %d out of range [0,6]", day)
	}
	resp, err := o.fetchForecast()
	if err != nil {
		return nil, err
	}
	return o.parseHourlyForecast(resp, day)
}

// FindLocationCandidates searches for locations matching a query.
func (o *OpenMeteo) FindLocationCandidates(query, lang string) ([]Location, error) {
	u := fmt.Sprintf("https://geocoding-api.open-meteo.com/v1/search?name=%s&language=%s",
		url.QueryEscape(query), url.QueryEscape(lang))

	resp, err := o.client.Get(u)
	if err != nil {
		return nil, fmt.Errorf("geocoding request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("geocoding API returned status %d", resp.StatusCode)
	}

	var geo geocodingResponse
	if err := json.NewDecoder(resp.Body).Decode(&geo); err != nil {
		return nil, fmt.Errorf("geocoding decode failed: %w", err)
	}

	locations := make([]Location, 0, len(geo.Results))
	for _, r := range geo.Results {
		locations = append(locations, Location{
			Name:        r.Name,
			Country:     r.Country,
			CountryCode: r.CountryCode,
			State:       r.Admin1,
			County:      r.Admin2,
			Altitude:    r.Elevation,
			Latitude:    r.Latitude,
			Longitude:   r.Longitude,
		})
	}
	return locations, nil
}

// --- internal fetch ---

func (o *OpenMeteo) fetchForecast() (*forecastResponse, error) {
	u := fmt.Sprintf(
		"https://api.open-meteo.com/v1/forecast?latitude=%f&longitude=%f"+
			"&daily=precipitation_probability_max,weathercode,temperature_2m_max,"+
			"temperature_2m_min,sunrise,sunset,precipitation_sum,"+
			"windspeed_10m_max,winddirection_10m_dominant,uv_index_max,wind_gusts_10m_max,"+
			"apparent_temperature_max,apparent_temperature_min"+
			"&current=relative_humidity_2m,temperature_2m,precipitation,weather_code,"+
			"pressure_msl,cloud_cover,surface_pressure,wind_speed_10m,winddirection_10m,is_day,"+
			"apparent_temperature"+
			"&hourly=precipitation_probability,temperature_2m,relativehumidity_2m,"+
			"precipitation,cloudcover,weathercode,pressure_msl,surface_pressure,"+
			"windspeed_10m,winddirection_10m,is_day,uv_index,wind_gusts_10m,"+
			"apparent_temperature"+
			"&forecast_days=7"+
			"&windspeed_unit=ms&timezone=auto",
		o.Latitude, o.Longitude)

	if o.Model != "" {
		u += "&models=" + url.QueryEscape(o.Model)
	}

	resp, err := o.client.Get(u)
	if err != nil {
		return nil, fmt.Errorf("forecast request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("forecast API returned status %d", resp.StatusCode)
	}

	var forecast forecastResponse
	if err := json.NewDecoder(resp.Body).Decode(&forecast); err != nil {
		return nil, fmt.Errorf("forecast decode failed: %w", err)
	}
	return &forecast, nil
}

// --- parsing ---

func (o *OpenMeteo) parseCurrentWeather(resp *forecastResponse) (*Weather, error) {
	current := resp.Current
	localNow := locationLocalNow(resp.UtcOffsetSeconds)

	var sunrise, sunset time.Time
	if len(resp.Daily.Sunrise) > 0 {
		sunrise, _ = parseISOTime(resp.Daily.Sunrise[0])
	}
	if len(resp.Daily.Sunset) > 0 {
		sunset, _ = parseISOTime(resp.Daily.Sunset[0])
	}

	w := &Weather{
		Main:                     getMainCategory(current.WeatherCode),
		Wid:                      current.WeatherCode,
		DateTime:                 localNow,
		FetchTime:                time.Now().UTC(),
		Icon:                     getIconName(current.WeatherCode, current.IsDay == 1),
		WindSpeed:                current.WindSpeed10m,
		WindDeg:                  current.WindDirection10m,
		Sunrise:                  sunrise,
		Sunset:                   sunset,
		Pressure:                 current.SurfacePressure,
		PressureSeaLevel:         current.PressureMSL,
		Humidity:                 current.RelativeHumidity2m,
		Clouds:                   current.CloudCover,
		Temp:                     current.Temperature2m,
		Altitude:                 resp.Elevation,
		Precipitation:            current.Precipitation,
		PrecipitationProbability: 0,
		UvIndex:                  0,
		WindGusts:                0,
		ApparentTemperature:      current.ApparentTemperature,
	}

	if w.Clouds > 65 && w.Main == "clouds" {
		w.Main = "heavy_clouds"
	}

	return w, nil
}

func (o *OpenMeteo) parseDailyForecast(resp *forecastResponse) ([]DailyWeather, error) {
	daily := resp.Daily
	if len(daily.Time) == 0 {
		return nil, fmt.Errorf("empty daily time array")
	}

	result := make([]DailyWeather, 0, len(daily.Time))
	for i := range daily.Time {
		dateTime, err := parseISOTime(daily.Time[i])
		if err != nil {
			continue
		}

		weatherCode := daily.WeatherCode[i]
		sunrise, _ := parseISOTime(daily.Sunrise[i])
		sunset, _ := parseISOTime(daily.Sunset[i])

		dw := DailyWeather{
			Weather: Weather{
				Main:                     getMainCategory(weatherCode),
				Wid:                      weatherCode,
				DateTime:                 dateTime,
				FetchTime:                time.Now().UTC(),
				Icon:                     getIconName(weatherCode, true),
				WindSpeed:                daily.WindSpeed10mMax[i],
				WindDeg:                  daily.WindDirection10mDominant[i],
				Sunrise:                  sunrise,
				Sunset:                   sunset,
				Temp:                     daily.Temperature2mMin[i],
				Altitude:                 resp.Elevation,
				Precipitation:            daily.PrecipitationSum[i],
				PrecipitationProbability: daily.PrecipitationProbabilityMax[i],
			},
			TempMin:                     daily.Temperature2mMin[i],
			TempMax:                     daily.Temperature2mMax[i],
			TempNightMin:                daily.Temperature2mMin[i],
			TempNightMax:                daily.Temperature2mMin[i],
			PrecipitationProbabilityMax: daily.PrecipitationProbabilityMax[i],
			UvIndexMax:                  daily.UvIndexMax[i],
			WindGustsMax:                daily.WindGusts10mMax[i],
			ApparentTemperatureMax:      daily.ApparentTemperatureMax[i],
			ApparentTemperatureMin:      daily.ApparentTemperatureMin[i],
		}
		result = append(result, dw)
	}

	return result, nil
}

func (o *OpenMeteo) parseHourlyForecast(resp *forecastResponse, day int) ([]Weather, error) {
	hourly := resp.Hourly
	if len(hourly.Time) == 0 {
		return nil, fmt.Errorf("empty hourly time array")
	}

	localNow := locationLocalNow(resp.UtcOffsetSeconds)

	// Bucket hourly entries by their location-local calendar day (wall clock),
	// NOT by 24h deltas from "now": a delta-based bucketing shifts the day
	// boundary to the current hour of day, producing lists like 10:00 → 9:00
	// instead of 00:00 → 23:00. All timestamps here are naive wall clock
	// (see parseISOTime), so plain date comparison is correct.
	//
	// Build the day boundary explicitly from localNow's wall-clock date
	// (Truncate(24h) works on the UTC epoch and would shift the date for
	// half-hour zones like +05:30).
	y, m, d := localNow.Date()
	targetDay := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).AddDate(0, 0, day)

	// Get sunrise/sunset for the target day from daily data
	var sunrise, sunset time.Time
	for i := range resp.Daily.Time {
		dailyTime, err := parseISOTime(resp.Daily.Time[i])
		if err != nil {
			continue
		}
		if dailyTime.Equal(targetDay) {
			sunrise, _ = parseISOTime(resp.Daily.Sunrise[i])
			sunset, _ = parseISOTime(resp.Daily.Sunset[i])
			break
		}
	}

	var result []Weather
	for i := range hourly.Time {
		entryTime, err := parseISOTime(hourly.Time[i])
		if err != nil {
			continue
		}
		if entryTime.Before(localNow) {
			continue
		}

		ey, em, ed := entryTime.Date()
		entryDay := time.Date(ey, em, ed, 0, 0, 0, 0, time.UTC)
		if !entryDay.Equal(targetDay) {
			continue
		}

		w := Weather{
			Main:                     getMainCategory(hourly.WeatherCode[i]),
			Wid:                      hourly.WeatherCode[i],
			DateTime:                 entryTime,
			FetchTime:                time.Now().UTC(),
			Icon:                     getIconName(hourly.WeatherCode[i], hourly.IsDay[i] == 1),
			WindSpeed:                hourly.WindSpeed10m[i],
			WindDeg:                  hourly.WindDirection10m[i],
			Sunrise:                  sunrise,
			Sunset:                   sunset,
			Pressure:                 hourly.SurfacePressure[i],
			PressureSeaLevel:         hourly.PressureMSL[i],
			Humidity:                 hourly.RelativeHumidity2m[i],
			Clouds:                   hourly.CloudCover[i],
			Temp:                     hourly.Temperature2m[i],
			Altitude:                 resp.Elevation,
			Precipitation:            hourly.Precipitation[i],
			PrecipitationProbability: hourly.PrecipitationProbability[i],
			UvIndex:                  hourly.UvIndex[i],
			WindGusts:                hourly.WindGusts10m[i],
			ApparentTemperature:      hourly.ApparentTemperature[i],
		}
		result = append(result, w)
	}

	return result, nil
}

// --- icon/condition helpers (use the maps from icon_mapping.go) ---

func getMainCategory(weatherCode int) string {
	if cat, ok := OmConditionMap[weatherCode]; ok {
		return cat
	}
	return "unknown"
}

func getIconName(weatherCode int, isDay bool) string {
	if isDay {
		if icon, ok := OmDayCodeToIcon[weatherCode]; ok {
			return icon
		}
	} else {
		if icon, ok := OmNightCodeToIcon[weatherCode]; ok {
			return icon
		}
	}
	return ""
}
