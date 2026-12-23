package weather

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type OpenTopo struct {
	client *http.Client
}

// NewOpenTopo creates an OpenTopo client with a 5s timeout.
func NewOpenTopo() *OpenTopo {
	return &OpenTopo{
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

type openTopoResponse struct {
	Status  string `json:"status"`
	Results []struct {
		Elevation float64 `json:"elevation"`
		Location  struct {
			Lat float64 `json:"lat"`
			Lng float64 `json:"lng"`
		} `json:"location"`
		Dataset string `json:"dataset"`
	} `json:"results"`
}

func (o *OpenTopo) GetAltitude(latitude, longitude float64) (*float64, error) {
	// Implementation for fetching altitude from OpenTopo API
	query := fmt.Sprintf(
		"https://api.opentopodata.org/v1/eudem25m?locations=%f,%f",
		latitude, longitude,
	)

	req, err := http.NewRequest(http.MethodGet, query, nil)
	if err != nil {
		return nil, fmt.Errorf("OpenTopo request build failed: %w", err)
	}
	req.Header.Set("User-Agent", "WAQD-Website/1.0 (https://waqd.de; webmaster@waqd.de)")

	response, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("OpenTopo request failed: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OpenTopo API returned status %d", response.StatusCode)
	}

	var resultData openTopoResponse
	if err := json.NewDecoder(response.Body).Decode(&resultData); err != nil {
		return nil, fmt.Errorf("OpenTopo decode failed: %w", err)
	}

	if resultData.Status != "OK" {
		return nil, fmt.Errorf("OpenTopo API error: %s", resultData.Status)
	}

	if len(resultData.Results) == 0 {
		return nil, fmt.Errorf("OpenTopo API returned no results")
	}

	elevation := resultData.Results[0].Elevation
	return &elevation, nil
}
