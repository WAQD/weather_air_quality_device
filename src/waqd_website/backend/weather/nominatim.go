package weather

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// NominatimGeocoding provides reverse geocoding via the OpenStreetMap
// Nominatim API. It resolves coordinates to a Location (name, country, etc.).
type NominatimGeocoding struct {
	client *http.Client
}

// NewNominatimGeocoding creates a Nominatim client with a 5s timeout.
func NewNominatimGeocoding() *NominatimGeocoding {
	return &NominatimGeocoding{
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

// nominatimResponse is the top-level JSON response from Nominatim reverse.
type nominatimResponse struct {
	Error   string           `json:"error"`
	Address nominatimAddress `json:"address"`
}

// nominatimAddress holds the address fields we care about.
type nominatimAddress struct {
	City        string `json:"city"`
	Town        string `json:"town"`
	Village     string `json:"village"`
	Suburb      string `json:"suburb"`
	Country     string `json:"country"`
	CountryCode string `json:"country_code"`
	State       string `json:"state"`
	Region      string `json:"region"`
	County      string `json:"county"`
}

// ReverseGeocoding resolves latitude/longitude to a Location using Nominatim.
// Returns nil if the API returns an error or the request fails.
func (n *NominatimGeocoding) ReverseGeocoding(latitude, longitude float64) (*Location, error) {
	query := fmt.Sprintf(
		"https://nominatim.openstreetmap.org/reverse?format=json&lat=%f&lon=%f",
		latitude, longitude,
	)

	request, err := http.NewRequest(http.MethodGet, query, nil)
	if err != nil {
		return nil, fmt.Errorf("nominatim request build failed: %w", err)
	}
	request.Header.Set("User-Agent", "WAQD-Website/1.0 (https://waqd.de; webmaster@waqd.de)")

	response, err := n.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("nominatim request failed: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("nominatim API returned status %d", response.StatusCode)
	}

	var data nominatimResponse
	if err := json.NewDecoder(response.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("nominatim decode failed: %w", err)
	}

	if data.Error != "" {
		return nil, fmt.Errorf("nominatim API error: %s", data.Error)
	}

	// Determine the best available name (first non-empty from priority list)
	name := firstNonEmpty(
		data.Address.City,
		data.Address.Town,
		data.Address.Village,
		data.Address.Suburb,
		"Unknown location",
	)

	// State: prefer "state", fall back to "region"
	state := firstNonEmpty(data.Address.State, data.Address.Region)

	loc := &Location{
		Name:        name,
		Country:     data.Address.Country,
		CountryCode: data.Address.CountryCode,
		State:       state,
		County:      data.Address.County,
		Latitude:    latitude,
		Longitude:   longitude,
		Altitude:    0.0, // Nominatim doesn't provide elevation
	}

	return loc, nil
}

// firstNonEmpty returns the first non-empty string from the arguments.
func firstNonEmpty(strings ...string) string {
	for _, s := range strings {
		if s != "" {
			return s
		}
	}
	return ""
}
