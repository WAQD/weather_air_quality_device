// Package weather contains the HTTP routes for /api/user/weather.
package weather

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"waqd/waqd-website-go/auth"
	"waqd/waqd-website-go/service"
	"waqd/waqd-website-go/weather"
)

// Routes holds the weather service dependency and registers handlers.
type Routes struct {
	service *service.WeatherService
}

// NewRoutes creates a Routes instance.
func NewRoutes(svc *service.WeatherService) *Routes {
	return &Routes{service: svc}
}

// Register mounts all weather routes onto the given Echo group.
func (r *Routes) Register(g *echo.Group) {
	g.GET("/search", r.searchLocations)
	g.GET("/reverse-geocode", r.reverseGeocode)
	g.GET("/location", r.getSavedLocation)
	g.PUT("/location", r.saveLocation)
	g.DELETE("/location", r.deleteSavedLocation)
	g.GET("/saved-locations", r.getSavedLocations)
	g.PUT("/saved-locations", r.addSavedLocation)
	g.DELETE("/saved-locations", r.removeSavedLocation)
	g.GET("", r.getWeather)
	g.GET("/preview", r.getWeatherPreview)
}

// --- request/response types ---

type locationPayload struct {
	Name        string  `json:"name"`
	Country     string  `json:"country"`
	State       string  `json:"state"`
	County      string  `json:"county"`
	CountryCode string  `json:"country_code"`
	Altitude    float64 `json:"altitude"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
}

type locationSearchResponse struct {
	Locations []locationPayload `json:"locations"`
}

type savedLocationResponse struct {
	Location *locationPayload `json:"location"`
}

type websiteWeatherResponse struct {
	Location        *locationPayload       `json:"location"`
	CurrentWeather  *weather.Weather       `json:"current_weather"`
	Forecast        []weather.DailyWeather `json:"forecast"`
	HourlyDaytime   [][]weather.Weather    `json:"hourly_daytime"`
	HourlyNighttime [][]weather.Weather    `json:"hourly_nighttime"`
	WeatherModel    string                 `json:"weather_model"`
	Cached          bool                   `json:"cached"`
}

// MarshalWebsiteWeatherResponse serializes the weather payload returned by
// the website endpoint. Kept as a small function so its JSON contract can be
// tested independently of authentication and database setup.
func MarshalWebsiteWeatherResponse(payload *service.WeatherPayload, loc *weather.Location, cached bool) ([]byte, error) {
	return json.Marshal(websiteWeatherResponse{
		Location:        toPayload(loc),
		CurrentWeather:  payload.CurrentWeather,
		Forecast:        payload.Forecast,
		HourlyDaytime:   payload.HourlyDaytime,
		HourlyNighttime: payload.HourlyNighttime,
		WeatherModel:    payload.WeatherModel,
		Cached:          cached,
	})
}

func toPayload(loc *weather.Location) *locationPayload {
	if loc == nil {
		return nil
	}
	return &locationPayload{
		Name:        loc.Name,
		Country:     loc.Country,
		State:       loc.State,
		County:      loc.County,
		CountryCode: loc.CountryCode,
		Altitude:    loc.Altitude,
		Latitude:    loc.Latitude,
		Longitude:   loc.Longitude,
	}
}

func fromPayload(p *locationPayload) weather.Location {
	if p == nil {
		return weather.Location{}
	}
	return weather.Location{
		Name:        p.Name,
		Country:     p.Country,
		State:       p.State,
		County:      p.County,
		CountryCode: p.CountryCode,
		Altitude:    p.Altitude,
		Latitude:    p.Latitude,
		Longitude:   p.Longitude,
	}
}

// --- handlers ---

// searchLocations GET /api/user/weather/search?query=...&lang=...
func (r *Routes) searchLocations(c *echo.Context) error {
	query := c.QueryParam("query")
	if len(query) < 2 {
		return echo.NewHTTPError(http.StatusBadRequest, "query must be at least 2 characters")
	}
	lang := c.QueryParam("lang")
	if lang == "" {
		lang = "en"
	}
	if len(lang) < 2 || len(lang) > 8 {
		return echo.NewHTTPError(http.StatusBadRequest, "lang must be 2-8 characters")
	}

	// TODO: get current user from auth middleware
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	locations, err := r.service.SearchLocations(query, lang)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	payloads := make([]locationPayload, len(locations))
	for i, loc := range locations {
		payloads[i] = *toPayload(&loc)
	}
	return c.JSON(http.StatusOK, locationSearchResponse{Locations: payloads})
}

// reverseGeocode GET /api/user/weather/reverse-geocode?latitude=...&longitude=...
func (r *Routes) reverseGeocode(c *echo.Context) error {
	lat, err := parseFloat(c.QueryParam("latitude"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid latitude")
	}
	lon, err := parseFloat(c.QueryParam("longitude"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid longitude")
	}

	resolved, err := r.service.ResolveLocationName(lat, lon)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, savedLocationResponse{Location: toPayload(resolved)})
}

// getSavedLocation GET /api/user/weather/location
func (r *Routes) getSavedLocation(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	loc, err := r.service.GetSavedLocation(currentUser.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, savedLocationResponse{Location: toPayload(loc)})
}

// saveLocation PUT /api/user/weather/location
func (r *Routes) saveLocation(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	var payload locationPayload
	if err := c.Bind(&payload); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	loc := fromPayload(&payload)
	saved, err := r.service.SaveLocation(currentUser.ID, loc)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, savedLocationResponse{Location: toPayload(saved)})
}

// deleteSavedLocation DELETE /api/user/weather/location
func (r *Routes) deleteSavedLocation(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	deleted, err := r.service.ClearSavedLocation(currentUser.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, map[string]bool{"deleted": deleted})
}

// getSavedLocations GET /api/user/weather/saved-locations
func (r *Routes) getSavedLocations(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	locations, err := r.service.GetSavedLocations(currentUser.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	payloads := make([]locationPayload, len(locations))
	for i, loc := range locations {
		payloads[i] = *toPayload(&loc)
	}
	return c.JSON(http.StatusOK, locationSearchResponse{Locations: payloads})
}

// addSavedLocation PUT /api/user/weather/saved-locations
func (r *Routes) addSavedLocation(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	var payload locationPayload
	if err := c.Bind(&payload); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	loc := fromPayload(&payload)
	if err := r.service.AddSavedLocation(currentUser.ID, loc); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, map[string]bool{"added": true})
}

// removeSavedLocation DELETE /api/user/weather/saved-locations?latitude=...&longitude=...
func (r *Routes) removeSavedLocation(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	lat, err := parseFloat(c.QueryParam("latitude"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid latitude")
	}
	lon, err := parseFloat(c.QueryParam("longitude"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid longitude")
	}

	deleted, err := r.service.RemoveSavedLocation(currentUser.ID, lat, lon)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, map[string]bool{"deleted": deleted})
}

// getWeather GET /api/user/weather?force=...
func (r *Routes) getWeather(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	force := c.QueryParam("force") == "true"

	payload, err := r.service.GetWeatherForUser(currentUser.ID, force)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, websiteWeatherResponse{
		Location:        toPayload(payload.Location),
		CurrentWeather:  payload.CurrentWeather,
		Forecast:        payload.Forecast,
		HourlyDaytime:   payload.HourlyDaytime,
		HourlyNighttime: payload.HourlyNighttime,
		WeatherModel:    payload.WeatherModel,
		Cached:          payload.Cached,
	})
}

// getWeatherPreview GET /api/user/weather/preview?latitude=...&longitude=...&...
func (r *Routes) getWeatherPreview(c *echo.Context) error {
	lat, err := parseFloat(c.QueryParam("latitude"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid latitude")
	}
	lon, err := parseFloat(c.QueryParam("longitude"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid longitude")
	}

	name := c.QueryParam("name")
	country := c.QueryParam("country")
	state := c.QueryParam("state")
	county := c.QueryParam("county")
	countryCode := c.QueryParam("country_code")
	altitude := parseFloatDefault(c.QueryParam("altitude"), 0.0)
	force := c.QueryParam("force") == "true"

	// Resolve incomplete location data from lat/lon using geo services
	if country == "" && state == "" {
		resolved, err := r.service.ResolveFullLocation(lat, lon)
		if err == nil && resolved != nil {
			if name == "" || name == "Selected location" || name == "GPS Location" {
				name = resolved.Name
			}
			country = resolved.Country
			state = resolved.State
			county = resolved.County
			countryCode = resolved.CountryCode
			altitude = resolved.Altitude
		}
	}

	if name == "" {
		name = "Selected location"
	}

	loc := weather.Location{
		Name:        name,
		Country:     country,
		State:       state,
		County:      county,
		CountryCode: countryCode,
		Altitude:    altitude,
		Latitude:    lat,
		Longitude:   lon,
	}

	payload, cached, err := r.service.GetWeatherForLocation(loc, force)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	responseJSON, err := MarshalWebsiteWeatherResponse(payload, &loc, cached)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	return c.Blob(http.StatusOK, "application/json", responseJSON)
}

// --- helpers ---

func parseFloat(s string) (float64, error) {
	return strconv.ParseFloat(s, 64)
}

func parseFloatDefault(s string, def float64) float64 {
	if s == "" {
		return def
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return def
	}
	return v
}
