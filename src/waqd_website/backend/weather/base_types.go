package weather

import (
	"fmt"
	"time"
)

type Location struct {
	Name        string  `json:"name"`
	Country     string  `json:"country"`
	State       string  `json:"state"`
	County      string  `json:"county"`
	CountryCode string  `json:"country_code"`
	Altitude    float64 `json:"altitude"`
	Longitude   float64 `json:"longitude"`
	Latitude    float64 `json:"latitude"`
}

func NewLocation(name, country, state, county, countryCode string,
	altitude, latitude, longitude float64) (*Location, error) {
	loc := Location{Name: name, Country: country, State: state, County: county, CountryCode: countryCode,
		Altitude: altitude, Longitude: longitude, Latitude: latitude}
	if err := loc.Validate(); err != nil {
		return nil, err
	}
	return &loc, nil
}

func (l Location) Validate() error {
	if l.Latitude < -90 || l.Latitude > 90 {
		return fmt.Errorf("invalid latitude: %f", l.Latitude)
	}
	if l.Longitude < -180 || l.Longitude > 180 {
		return fmt.Errorf("invalid longitude: %f", l.Longitude)
	}
	return nil
}

// Timestamp fields (TIMEZONE CONTRACT — read before changing serialization):
//
//   - DateTime, Sunrise, Sunset are NAIVE LOCATION-LOCAL wall-clock times at
//     the weather location (Open-Meteo is fetched with timezone=auto). Go's
//     time.Parse without a zone assigns UTC internally, so JSON marshaling
//     emits them with a misleading "Z" suffix (e.g. "2026-12-25T15:56:00Z"
//     actually means 15:56 local time AT THE WEATHER LOCATION, not UTC).
//     Clients MUST ignore any trailing zone designator on these fields and
//     display the wall-clock fields verbatim (see frontend src/utils/
//     timeFormat.ts parseWeatherTime()). Do NOT convert them to the client
//     timezone.
//   - FetchTime is a genuine UTC instant (time.Now().UTC()) and serializes
//     with a correct "Z" suffix; clients MAY convert it to their own
//     timezone for display (e.g. "last updated").
type Weather struct {
	Main                     string    `json:"main"`       // condition name
	Wid                      int       `json:"wid"`        // provider specific weather id
	DateTime                 time.Time `json:"date_time"`  // naive location-local wall clock of the point or day (see TIMEZONE CONTRACT above)
	FetchTime                time.Time `json:"fetch_time"` // real UTC instant
	Icon                     string    `json:"icon"`       // icon name
	WindSpeed                float64   `json:"wind_speed"` // m/s
	WindDeg                  float64   `json:"wind_deg"`
	Sunrise                  time.Time `json:"sunrise"`                   // naive location-local wall clock (see TIMEZONE CONTRACT above)
	Sunset                   time.Time `json:"sunset"`                    // naive location-local wall clock (see TIMEZONE CONTRACT above)
	Pressure                 float64   `json:"pressure"`                  // hPa
	PressureSeaLevel         float64   `json:"pressure_sea_level"`        // = 1013 # default, TODO deprecate (or the other?)
	Humidity                 float64   `json:"humidity"`                  // percent
	Clouds                   float64   `json:"clouds"`                    // percent cloudiness TODO deprecate
	Temp                     float64   `json:"temp"`                      // degC
	Altitude                 float64   `json:"altitude"`                  // elevation of location in meters, deprecated, use from location instead
	Precipitation            float64   `json:"precipitation"`             // mm, optional
	PrecipitationProbability float64   `json:"precipitation_probability"` // percent, optional for hourly
	UvIndex                  float64   `json:"uv_index"`                  // UV index (unitless), optional
	WindGusts                float64   `json:"wind_gusts"`                // m/s, wind gust speed, optional
	ApparentTemperature      float64   `json:"apparent_temperature"`      // degC, "feels like" temperature, optional
}

func NewWeather(main string, wid int, date_time time.Time,
	icon string, windSpeed, windDeg float64, sunrise, sunset time.Time,
	pressure, pressureSeaLevel, humidity, clouds, temp,
	altitude, precipitation, precipitationProbability,
	uvIndex, windGusts, apparentTemperature float64) (*Weather, error) {
	weather := Weather{
		Main:                     main,
		Wid:                      wid,
		DateTime:                 date_time,
		FetchTime:                time.Now().UTC(),
		Icon:                     icon,
		WindSpeed:                windSpeed,
		WindDeg:                  windDeg,
		Sunrise:                  sunrise,
		Sunset:                   sunset,
		Pressure:                 pressure,
		PressureSeaLevel:         pressureSeaLevel,
		Humidity:                 humidity,
		Clouds:                   clouds,
		Temp:                     temp,
		Altitude:                 altitude,
		Precipitation:            precipitation,
		PrecipitationProbability: precipitationProbability,
		UvIndex:                  uvIndex,
		WindGusts:                windGusts,
		ApparentTemperature:      apparentTemperature,
	}
	if clouds > 65 && main == "clouds" {
		weather.Main = "heavy_clouds"
	}
	return &weather, nil
}

// normalizeToDay takes only the time-of-day from t and applies it to ref's
// calendar day. Sunrise/sunset arrive as unix timestamps (see
// ow_new_day_cw.json) and may carry a different date than date_time — but
// the time-of-day is accurate within a day, so we compare on date_time's day.
func normalizeToDay(t, ref time.Time) time.Time {
	y, m, d := ref.Date()
	return time.Date(y, m, d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

func isDaytime(sunrise, sunset time.Time, date_time *time.Time) bool {
	if date_time == nil {
		now := time.Now().UTC()
		date_time = &now
	}
	sunriseOnDay := normalizeToDay(sunrise, *date_time)
	sunsetOnDay := normalizeToDay(sunset, *date_time)
	return date_time.After(sunriseOnDay) && date_time.Before(sunsetOnDay)
}

func IsDaytime(w *Weather) bool {
	return isDaytime(w.Sunrise, w.Sunset, &w.DateTime)
}

type DailyWeather struct {
	Weather
	TempMin                     float64 `json:"temp_min"`
	TempMax                     float64 `json:"temp_max"`
	TempNightMin                float64 `json:"temp_night_min"`
	TempNightMax                float64 `json:"temp_night_max"`
	PrecipitationProbabilityMax float64 `json:"precipitation_probability_max"`
	UvIndexMax                  float64 `json:"uv_index_max"`
	WindGustsMax                float64 `json:"wind_gusts_max"`
	ApparentTemperatureMax      float64 `json:"apparent_temperature_max"`
	ApparentTemperatureMin      float64 `json:"apparent_temperature_min"`
}

type Beaufort int

const (
	Calm Beaufort = iota
	LightAir
	LightBreeze
	GentleBreeze
	ModerateBreeze
	FreshBreeze
	StrongBreeze
	HighWind
	Gale
	SevereGale
	Storm
	ViolentStorm
	Hurricane
)

var beaufortMaxSpeed = map[Beaufort]float64{
	Calm:           0.5,
	LightAir:       1.5,
	LightBreeze:    3.3,
	GentleBreeze:   5.5,
	ModerateBreeze: 7.9,
	FreshBreeze:    10.7,
	StrongBreeze:   13.8,
	HighWind:       17.1,
	Gale:           20.7,
	SevereGale:     24.4,
	Storm:          28.4,
	ViolentStorm:   32.6,
	Hurricane:      32.7,
}

func BeaufortFromWindSpeed(speed float64) Beaufort {
	for _, b := range []Beaufort{Calm, LightAir, LightBreeze, GentleBreeze, ModerateBreeze, FreshBreeze, StrongBreeze, HighWind, Gale, SevereGale, Storm, ViolentStorm, Hurricane} {
		if speed <= beaufortMaxSpeed[b] {
			return b
		}
	}
	return Hurricane
}

// WeatherQuality describes goodness of weather conditions.
// Higher is better (the numbers don't mean anything specific).
type WeatherQuality int

const (
	Tornado WeatherQuality = iota
	Squall
	Ash
	Thunderstorm
	Hail
	Snow
	FreezingRain
	Shower
	Rain
	Drizzle
	Haze
	Fog
	Dust
	Mist
	Sand
	Smoke
	HeavyClouds
	Clouds
	Clear
)

type WeatherProvider interface {
	GetCurrentWeather() (*Weather, error)
	Get7DayForecast() ([]DailyWeather, error)
	GetHourlyForecast(day int) ([]Weather, error)
}
