// Package blocked asks OONI in which countries Telegram fails today.
//
// OONI (https://ooni.org) collects network tests from volunteers in almost every country. A list that
// is written by hand gets old: countries block Telegram, and open it again, several times a year.
package blocked

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"
)

// Fallback is the answer of December 2026. It is used when OONI cannot be asked.
var Fallback = []string{"CN", "IQ", "IR", "JO", "LR", "PK", "RU", "TZ"}

const (
	days    = 30  // how far back the tests may lie
	enough  = 100 // fewer tests say too little about a country
	timeout = 60 * time.Second
)

var api = "https://api.ooni.io/api/v1/aggregation"

// Countries lists the countries in which more than half of the tests of the last 30 days found that Telegram does not work.
func Countries(ctx context.Context, now time.Time) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	address := fmt.Sprintf("%s?test_name=telegram&axis_x=probe_cc&since=%s&until=%s", api, now.AddDate(0, 0, -days).Format(time.DateOnly), now.Format(time.DateOnly))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var answer struct {
		Result []struct {
			Country   string `json:"probe_cc"`
			Tests     int    `json:"measurement_count"`
			Anomaly   int    `json:"anomaly_count"`
			Confirmed int    `json:"confirmed_count"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&answer); err != nil {
		return nil, err
	}
	var out []string
	for _, r := range answer.Result {
		if len(r.Country) == 2 && r.Country != "ZZ" && r.Tests >= enough && 2*(r.Anomaly+r.Confirmed) > r.Tests {
			out = append(out, r.Country)
		}
	}
	// Nobody blocks Telegram, or half of the world does: that is rather a fault in the answer.
	if len(answer.Result) < 50 || len(out) == 0 || len(out) > 40 {
		return nil, fmt.Errorf("strange answer: %d countries, %d with a block", len(answer.Result), len(out))
	}
	slices.Sort(out)
	return out, nil
}
