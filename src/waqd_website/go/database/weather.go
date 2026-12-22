package database

import (
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"waqd/waqd-website-go/weather"
)

// WeatherStore provides access to user weather locations.
// It implements service.LocationStore.
type WeatherStore struct {
	db *sqlx.DB
}

func NewWeatherStore(db *sqlx.DB) *WeatherStore {
	return &WeatherStore{db: db}
}

func (store *WeatherStore) toLocation(row UserWeatherLocation) weather.Location {
	return weather.Location{
		Name:        row.Name,
		Country:     row.Country,
		State:       row.State,
		County:      row.County,
		CountryCode: row.CountryCode,
		Altitude:    row.Altitude,
		Latitude:    row.Latitude,
		Longitude:   row.Longitude,
	}
}

// GetSavedLocation returns the user's single saved weather location, or nil if none.
func (store *WeatherStore) GetSavedLocation(userID int) (*weather.Location, error) {
	var row UserWeatherLocation
	err := store.db.Get(&row, "SELECT * FROM user_weather_location WHERE user_id = $1", userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	location := store.toLocation(row)
	return &location, nil
}

// SaveLocation inserts or updates the user's single saved weather location.
func (store *WeatherStore) SaveLocation(userID int, loc weather.Location) (*weather.Location, error) {
	now := time.Now().UTC()
	_, err := store.db.Exec(`
		INSERT INTO user_weather_location
			(user_id, name, country, state, county, country_code, altitude, latitude, longitude, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (user_id) DO UPDATE SET
			name = $2, country = $3, state = $4, county = $5,
			country_code = $6, altitude = $7, latitude = $8, longitude = $9,
			updated_at = $10`,
		userID, loc.Name, loc.Country, loc.State, loc.County,
		loc.CountryCode, loc.Altitude, loc.Latitude, loc.Longitude, now)
	if err != nil {
		return nil, err
	}
	return &loc, nil
}

// ClearSavedLocation removes the user's saved weather location.
func (store *WeatherStore) ClearSavedLocation(userID int) (bool, error) {
	result, err := store.db.Exec("DELETE FROM user_weather_location WHERE user_id = $1", userID)
	if err != nil {
		return false, err
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

// GetSavedLocations returns all saved locations for the user.
func (store *WeatherStore) GetSavedLocations(userID int) ([]weather.Location, error) {
	var rows []UserSavedWeatherLocation
	err := store.db.Select(&rows,
		"SELECT * FROM user_saved_weather_location WHERE user_id = $1", userID)
	if err != nil {
		return nil, err
	}
	locations := make([]weather.Location, len(rows))
	for i, row := range rows {
		locations[i] = store.toLocation(UserWeatherLocation{
			Name:        row.Name,
			Country:     row.Country,
			State:       row.State,
			County:      row.County,
			CountryCode: row.CountryCode,
			Altitude:    row.Altitude,
			Latitude:    row.Latitude,
			Longitude:   row.Longitude,
		})
	}
	return locations, nil
}

// AddSavedLocation adds a location to the user's saved list.
// Duplicate coordinates (within 0.001) are ignored.
func (store *WeatherStore) AddSavedLocation(userID int, loc weather.Location) error {
	var existing []UserSavedWeatherLocation
	err := store.db.Select(&existing,
		"SELECT latitude, longitude FROM user_saved_weather_location WHERE user_id = $1", userID)
	if err != nil {
		return err
	}
	for _, row := range existing {
		if absFloat(row.Latitude-loc.Latitude) < 0.001 && absFloat(row.Longitude-loc.Longitude) < 0.001 {
			return nil // already saved
		}
	}

	_, err = store.db.Exec(`
		INSERT INTO user_saved_weather_location
			(user_id, name, country, state, county, country_code, altitude, latitude, longitude, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		userID, loc.Name, loc.Country, loc.State, loc.County,
		loc.CountryCode, loc.Altitude, loc.Latitude, loc.Longitude, time.Now().UTC())
	return err
}

// RemoveSavedLocation removes a saved location by approximate coordinates.
func (store *WeatherStore) RemoveSavedLocation(userID int, latitude, longitude float64) (bool, error) {
	result, err := store.db.Exec(`
		DELETE FROM user_saved_weather_location
		WHERE user_id = $1 AND ABS(latitude - $2) < 0.001 AND ABS(longitude - $3) < 0.001`,
		userID, latitude, longitude)
	if err != nil {
		return false, err
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

func absFloat(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

// ensure WeatherStore satisfies the interface at compile time.
var _ interface {
	GetSavedLocation(userID int) (*weather.Location, error)
	SaveLocation(userID int, loc weather.Location) (*weather.Location, error)
	ClearSavedLocation(userID int) (bool, error)
	GetSavedLocations(userID int) ([]weather.Location, error)
	AddSavedLocation(userID int, loc weather.Location) error
	RemoveSavedLocation(userID int, latitude, longitude float64) (bool, error)
} = (*WeatherStore)(nil)
