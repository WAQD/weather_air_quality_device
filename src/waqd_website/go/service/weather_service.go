// Package service contains the weather service with caching, mirroring
// waqd_website/service/weather_service.py.
package service

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"waqd/waqd-website-go/weather"
)

// LocationStore abstracts persistence of user weather locations.
// The real implementation will live in the database package; for now
// routes can use a dummy or the service can be wired without it.
type LocationStore interface {
	GetSavedLocation(userID int) (*weather.Location, error)
	SaveLocation(userID int, loc weather.Location) (*weather.Location, error)
	ClearSavedLocation(userID int) (bool, error)
	GetSavedLocations(userID int) ([]weather.Location, error)
	AddSavedLocation(userID int, loc weather.Location) error
	RemoveSavedLocation(userID int, latitude, longitude float64) (bool, error)
}

// WeatherService holds caches and coordinates weather data fetching.
// It is the single owner of all caching state; the OpenMeteo client
// itself is stateless.
type WeatherService struct {
	mu            sync.RWMutex
	searchCache   map[string]searchCacheEntry
	weatherCache  map[string]weatherCacheEntry
	fetchLocks    map[string]*sync.Mutex
	providerCache map[string]*weather.OpenMeteo

	store      LocationStore
	searchTTL  time.Duration
	weatherTTL time.Duration
}

type searchCacheEntry struct {
	expiresAt time.Time
	locations []weather.Location
}

type weatherCacheEntry struct {
	expiresAt time.Time
	payload   *WeatherPayload
}

// WeatherPayload mirrors the dict returned by the Python service.
type WeatherPayload struct {
	Location        *weather.Location      `json:"location"`
	CurrentWeather  *weather.Weather       `json:"current_weather"`
	Forecast        []weather.DailyWeather `json:"forecast"`
	HourlyDaytime   [][]weather.Weather    `json:"hourly_daytime"`
	HourlyNighttime [][]weather.Weather    `json:"hourly_nighttime"`
	WeatherModel    string                 `json:"weather_model"`
	Cached          bool                   `json:"cached"`
}

// NewWeatherService creates a WeatherService with default TTLs.
// store may be nil until the database layer is wired in.
func NewWeatherService(store LocationStore) *WeatherService {
	return &WeatherService{
		store:         store,
		searchCache:   make(map[string]searchCacheEntry),
		weatherCache:  make(map[string]weatherCacheEntry),
		fetchLocks:    make(map[string]*sync.Mutex),
		providerCache: make(map[string]*weather.OpenMeteo),
		searchTTL:     12 * time.Hour,
		weatherTTL:    15 * time.Minute,
	}
}

// SearchLocations returns location candidates for a query, using a cache.
func (s *WeatherService) SearchLocations(query, lang string) ([]weather.Location, error) {
	cleanedQuery := strings.TrimSpace(query)
	if cleanedQuery == "" {
		return nil, nil
	}

	cacheKey := fmt.Sprintf("%s:%s", lang, strings.ToLower(cleanedQuery))
	now := time.Now().UTC()

	// Fast path: read lock, check cache
	s.mu.RLock()
	entry, ok := s.searchCache[cacheKey]
	s.mu.RUnlock()
	if ok && entry.expiresAt.After(now) {
		return entry.locations, nil
	}

	// Cache miss: fetch (no lock held during network call)
	om := weather.NewOpenMeteo(0, 0, "") // geocoding doesn't need coords
	locations, err := om.FindLocationCandidates(cleanedQuery, lang)
	if err != nil {
		return nil, err
	}

	// Store in cache
	s.mu.Lock()
	s.searchCache[cacheKey] = searchCacheEntry{
		expiresAt: now.Add(s.searchTTL),
		locations: locations,
	}
	s.mu.Unlock()

	return locations, nil
}

// GetWeatherForLocation returns the full weather payload for a location,
// using a cache with per-key fetch locking.
func (s *WeatherService) GetWeatherForLocation(loc weather.Location, force bool) (*WeatherPayload, bool, error) {
	cacheKey := normalizeLocationKey(loc)
	now := time.Now().UTC()

	// Fast path: check cache without fetch lock
	if !force {
		s.mu.RLock()
		entry, ok := s.weatherCache[cacheKey]
		s.mu.RUnlock()
		if ok && entry.expiresAt.After(now) {
			return entry.payload, true, nil
		}
	}

	// Acquire per-key fetch lock
	fetchLock := s.getFetchLock(cacheKey)
	fetchLock.Lock()
	defer fetchLock.Unlock()

	// Double-check cache after acquiring fetch lock
	if !force {
		s.mu.RLock()
		entry, ok := s.weatherCache[cacheKey]
		s.mu.RUnlock()
		if ok && entry.expiresAt.After(time.Now().UTC()) {
			return entry.payload, true, nil
		}
	}

	// Fetch from provider
	provider := s.getProvider(loc)
	currentWeather, err := provider.GetCurrentWeather()
	if err != nil {
		return nil, false, fmt.Errorf("fetch current weather: %w", err)
	}

	forecast, err := provider.Get7DayForecast()
	if err != nil {
		return nil, false, fmt.Errorf("fetch 7-day forecast: %w", err)
	}

	// If the provider returned an empty daily list (e.g. near midnight),
	// synthesize today's entry from the current weather so forecast[0] is
	// always today and downstream consumers (widget, UI) keep correct day
	// alignment.
	forecast = ensureForecastNotEmpty(currentWeather, forecast)

	hourlyDaytime := make([][]weather.Weather, 7)
	hourlyNighttime := make([][]weather.Weather, 7)

	for day := range 7 {
		hourly, err := provider.GetHourlyForecast(day)
		if err != nil {
			return nil, false, fmt.Errorf("fetch hourly forecast day %d: %w", day, err)
		}
		for _, point := range hourly {
			if weather.IsDaytime(&point) {
				hourlyDaytime[day] = append(hourlyDaytime[day], point)
			} else {
				hourlyNighttime[day] = append(hourlyNighttime[day], point)
			}
		}
	}

	payload := &WeatherPayload{
		Location:        &loc,
		CurrentWeather:  currentWeather,
		Forecast:        forecast,
		HourlyDaytime:   hourlyDaytime,
		HourlyNighttime: hourlyNighttime,
		WeatherModel:    "best_match",
		Cached:          false,
	}

	// Store in cache
	s.mu.Lock()
	s.weatherCache[cacheKey] = weatherCacheEntry{
		expiresAt: time.Now().UTC().Add(s.weatherTTL),
		payload:   payload,
	}
	s.mu.Unlock()

	return payload, false, nil
}

// InvalidateWeatherCache removes all cached entries for a location.
func (s *WeatherService) InvalidateWeatherCache(loc weather.Location) {
	locationKey := normalizeLocationKey(loc)
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.weatherCache {
		if len(key) >= len(locationKey) && key[:len(locationKey)] == locationKey {
			delete(s.weatherCache, key)
		}
	}
}

// --- DB wrapper methods (delegate to LocationStore) ---

// GetSavedLocation returns the user's saved weather location, or nil.
func (s *WeatherService) GetSavedLocation(userID int) (*weather.Location, error) {
	if s.store == nil {
		return nil, nil
	}
	return s.store.GetSavedLocation(userID)
}

// SaveLocation persists the user's weather location and invalidates cache.
func (s *WeatherService) SaveLocation(userID int, loc weather.Location) (*weather.Location, error) {
	if s.store == nil {
		return nil, fmt.Errorf("no location store configured")
	}
	saved, err := s.store.SaveLocation(userID, loc)
	if err != nil {
		return nil, err
	}
	s.InvalidateWeatherCache(*saved)
	return saved, nil
}

// ClearSavedLocation removes the user's saved weather location.
func (s *WeatherService) ClearSavedLocation(userID int) (bool, error) {
	if s.store == nil {
		return false, nil
	}
	return s.store.ClearSavedLocation(userID)
}

// GetSavedLocations returns all saved locations for the user.
func (s *WeatherService) GetSavedLocations(userID int) ([]weather.Location, error) {
	if s.store == nil {
		return nil, nil
	}
	return s.store.GetSavedLocations(userID)
}

// AddSavedLocation adds a location to the user's saved list.
func (s *WeatherService) AddSavedLocation(userID int, loc weather.Location) error {
	if s.store == nil {
		return fmt.Errorf("no location store configured")
	}
	return s.store.AddSavedLocation(userID, loc)
}

// RemoveSavedLocation removes a saved location by coordinates.
func (s *WeatherService) RemoveSavedLocation(userID int, latitude, longitude float64) (bool, error) {
	if s.store == nil {
		return false, nil
	}
	return s.store.RemoveSavedLocation(userID, latitude, longitude)
}

// GetWeatherForUser returns the weather payload for the user's saved location.
// If no location is saved, returns a payload with nil location and empty data.
func (s *WeatherService) GetWeatherForUser(userID int, force bool) (*WeatherPayload, error) {
	loc, err := s.GetSavedLocation(userID)
	if err != nil {
		return nil, err
	}
	if loc == nil {
		return &WeatherPayload{
			WeatherModel: "best_match",
			Cached:       false,
		}, nil
	}

	payload, cached, err := s.GetWeatherForLocation(*loc, force)
	if err != nil {
		return nil, err
	}
	payload.Location = loc
	payload.Cached = cached
	return payload, nil
}

// --- geocoding wrappers ---

// ResolveLocationName resolves coordinates to a named Location via Nominatim.
func (s *WeatherService) ResolveLocationName(latitude, longitude float64) (*weather.Location, error) {
	n := weather.NewNominatimGeocoding()
	return n.ReverseGeocoding(latitude, longitude)
}

// ResolveFullLocation resolves coordinates to a Location with altitude via
// Nominatim + OpenTopo. Falls back to altitude=0 if OpenTopo fails.
func (s *WeatherService) ResolveFullLocation(latitude, longitude float64) (*weather.Location, error) {
	n := weather.NewNominatimGeocoding()
	loc, err := n.ReverseGeocoding(latitude, longitude)
	if err != nil || loc == nil {
		return nil, err
	}

	topo := weather.NewOpenTopo()
	altitude, err := topo.GetAltitude(latitude, longitude)
	if err == nil && altitude != nil {
		loc.Altitude = *altitude
	} else {
		loc.Altitude = 0.0
	}
	return loc, nil
}

// --- internal helpers ---

func (s *WeatherService) getFetchLock(key string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	lock, ok := s.fetchLocks[key]
	if !ok {
		lock = &sync.Mutex{}
		s.fetchLocks[key] = lock
	}
	return lock
}

func (s *WeatherService) getProvider(loc weather.Location) *weather.OpenMeteo {
	key := normalizeLocationKey(loc)
	s.mu.RLock()
	provider, ok := s.providerCache[key]
	s.mu.RUnlock()
	if ok {
		return provider
	}

	provider = weather.NewOpenMeteo(loc.Longitude, loc.Latitude, "")
	s.mu.Lock()
	s.providerCache[key] = provider
	s.mu.Unlock()
	return provider
}

func normalizeLocationKey(loc weather.Location) string {
	return fmt.Sprintf("%.3f:%.3f", loc.Latitude, loc.Longitude)
}

// ensureForecastNotEmpty returns the forecast unchanged if it has entries.
// If it is empty but current weather is available, it synthesizes a single
// "today" entry from the current weather so forecast[0] is always today and
// downstream consumers (widget, UI) keep correct day alignment.
func ensureForecastNotEmpty(current *weather.Weather, forecast []weather.DailyWeather) []weather.DailyWeather {
	if len(forecast) > 0 || current == nil {
		return forecast
	}
	return []weather.DailyWeather{{
		Weather:                *current,
		TempMin:                current.Temp,
		TempMax:                current.Temp,
		TempNightMin:           current.Temp,
		TempNightMax:           current.Temp,
		ApparentTemperatureMin: current.ApparentTemperature,
		ApparentTemperatureMax: current.ApparentTemperature,
	}}
}
