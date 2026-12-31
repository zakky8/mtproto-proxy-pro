package blocked

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2027, 1, 4, 4, 0, 0, 0, time.UTC)

func serve(t *testing.T, status int, body string) *string {
	t.Helper()
	asked := new(string)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = r.URL.RawQuery
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	old := api
	api = s.URL
	t.Cleanup(func() { api = old; s.Close() })
	return asked
}

func row(cc string, tests, anomaly, confirmed int) string {
	return fmt.Sprintf(`{"probe_cc":%q,"measurement_count":%d,"anomaly_count":%d,"confirmed_count":%d,"ok_count":0,"failure_count":0}`, cc, tests, anomaly, confirmed)
}

func answer(rows ...string) string {
	for i := range 60 { // countries without a block
		rows = append(rows, row(string([]byte{'A' + byte(i%26), 'A' + byte(i/26)}), 500, 3, 0))
	}
	return `{"result":[` + strings.Join(rows, ",") + `]}`
}

func TestCountries(t *testing.T) {
	asked := serve(t, 200, answer(
		row("RU", 50872, 44826, 0),
		row("IR", 4751, 4000, 152), // both kinds count
		row("VN", 1265, 2, 0),
		row("UZ", 453, 149, 0), // one third: not enough
		row("TM", 8, 8, 0),     // too few tests
		row("PK", 100, 51, 0),
		row("ET", 100, 50, 0),  // exactly half: not more than half
		row("ZZ", 900, 900, 0), // unknown place
	))
	got, err := Countries(context.Background(), now)
	if err != nil || !slices.Equal(got, []string{"IR", "PK", "RU"}) {
		t.Errorf("got %v, %v", got, err)
	}
	if !strings.Contains(*asked, "since=2026-12-05") || !strings.Contains(*asked, "until=2027-01-04") {
		t.Errorf("asked for %s", *asked)
	}
}

func TestStrangeAnswers(t *testing.T) {
	var all []string
	for i := range 60 {
		all = append(all, row(string([]byte{'A' + byte(i%26), 'N' + byte(i/26)}), 500, 499, 0))
	}
	for name, a := range map[string]struct {
		status int
		body   string
	}{
		"error":              {500, "{}"},
		"no JSON":            {200, "<html>"},
		"empty":              {200, `{"result":[]}`},
		"no block at all":    {200, answer()},
		"everything blocked": {200, `{"result":[` + strings.Join(all, ",") + `]}`},
	} {
		serve(t, a.status, a.body)
		if got, err := Countries(context.Background(), now); err == nil {
			t.Errorf("%s: got %v without an error", name, got)
		}
	}
}
