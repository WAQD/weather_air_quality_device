package weather

// Open-Meteo API response shapes.
//
// These structs mirror the JSON returned by the Open-Meteo forecast and
// geocoding APIs. They are decode-only: encoding/json fills them from the
// wire format, and the parsing functions in open_meteo.go translate them
// into our domain types (Weather, DailyWeather, Location).

// forecastResponse is the top-level Open-Meteo forecast API response.
type forecastResponse struct {
	Elevation        float64     `json:"elevation"`
	UtcOffsetSeconds int         `json:"utc_offset_seconds"`
	Current          currentData `json:"current"`
	Daily            dailyData   `json:"daily"`
	Hourly           hourlyData  `json:"hourly"`
}

// currentData holds the "current" block of the forecast response.
type currentData struct {
	Time                string  `json:"time"` // ISO 8601 datetime string
	Interval            int     `json:"interval"`
	Temperature2m       float64 `json:"temperature_2m"`
	WindSpeed10m        float64 `json:"wind_speed_10m"`
	WindDirection10m    float64 `json:"winddirection_10m"`
	RelativeHumidity2m  float64 `json:"relative_humidity_2m"`
	PressureMSL         float64 `json:"pressure_msl"`
	SurfacePressure     float64 `json:"surface_pressure"`
	CloudCover          float64 `json:"cloud_cover"`
	Precipitation       float64 `json:"precipitation"`
	WeatherCode         int     `json:"weather_code"`
	IsDay               int     `json:"is_day"`
	ApparentTemperature float64 `json:"apparent_temperature"`
}

// dailyData holds the "daily" block: parallel arrays indexed by day.
type dailyData struct {
	Time                        []string  `json:"time"`
	WeatherCode                 []int     `json:"weathercode"`
	Temperature2mMax            []float64 `json:"temperature_2m_max"`
	Temperature2mMin            []float64 `json:"temperature_2m_min"`
	Sunrise                     []string  `json:"sunrise"`
	Sunset                      []string  `json:"sunset"`
	PrecipitationSum            []float64 `json:"precipitation_sum"`
	PrecipitationProbabilityMax []float64 `json:"precipitation_probability_max"`
	WindSpeed10mMax             []float64 `json:"windspeed_10m_max"`
	WindDirection10mDominant    []float64 `json:"winddirection_10m_dominant"`
	UvIndexMax                  []float64 `json:"uv_index_max"`
	WindGusts10mMax             []float64 `json:"wind_gusts_10m_max"`
	ApparentTemperatureMax      []float64 `json:"apparent_temperature_max"`
	ApparentTemperatureMin      []float64 `json:"apparent_temperature_min"`
}

// hourlyData holds the "hourly" block: parallel arrays indexed by hour.
type hourlyData struct {
	Time                     []string  `json:"time"`
	WeatherCode              []int     `json:"weathercode"`
	Temperature2m            []float64 `json:"temperature_2m"`
	RelativeHumidity2m       []float64 `json:"relativehumidity_2m"`
	Precipitation            []float64 `json:"precipitation"`
	PrecipitationProbability []float64 `json:"precipitation_probability"`
	CloudCover               []float64 `json:"cloudcover"`
	PressureMSL              []float64 `json:"pressure_msl"`
	SurfacePressure          []float64 `json:"surface_pressure"`
	WindSpeed10m             []float64 `json:"windspeed_10m"`
	WindDirection10m         []float64 `json:"winddirection_10m"`
	IsDay                    []int     `json:"is_day"`
	UvIndex                  []float64 `json:"uv_index"`
	WindGusts10m             []float64 `json:"wind_gusts_10m"`
	ApparentTemperature      []float64 `json:"apparent_temperature"`
}

// geocodingResponse is the top-level Open-Meteo geocoding API response.
type geocodingResponse struct {
	Results []geocodingResult `json:"results"`
}

// geocodingResult is a single location match from the geocoding API.
type geocodingResult struct {
	Name        string  `json:"name"`
	Country     string  `json:"country"`
	CountryCode string  `json:"country_code"`
	Admin1      string  `json:"admin1"`
	Admin2      string  `json:"admin2"`
	Elevation   float64 `json:"elevation"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
}
