package publish

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zakky8/mtproto-proxy-pro/internal/model"
)

func TestWrite(t *testing.T) {
	const key = "0123456789abcdef0123456789abcdef"
	list := []model.Proxy{
		{Server: "slow.example", Port: 443, Secret: "ee" + key + "6578616d706c652e636f6d", Type: model.TypeEE, Country: "DE", LatencyMS: 300, Life: 60},
		{Server: "fast.example", Port: 8080, Secret: key, Type: model.TypePlain, Country: "FI", LatencyMS: 20, Life: 10},
		{Server: "inside.example", Port: 8880, Secret: "dd" + key, Type: model.TypeDD, Country: "IR", LatencyMS: 100, Life: 30, ReachableFrom: []string{"IR"}},
		{Server: "192.0.2.4", Port: 8080, Secret: key, Type: model.TypePlain, Country: "", LatencyMS: 50, Life: 5},
	}
	d := New(list, "2027-01-04T04:00:00Z", 3, 9)
	if d.Count != 4 || d.CensorshipResistant != 2 || d.ReachableFrom["IR"] != 1 || d.Proxies[0].Server != "slow.example" {
		t.Errorf("got %+v", d)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "by_country"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "by_country", "FR.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, d, map[string]string{"updated": "2027-01-04"}); err != nil {
		t.Fatal(err)
	}
	servers := func(name string) string { // in the order of the file
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, line := range strings.Split(string(b), "\n") {
			if _, rest, ok := strings.Cut(line, "server="); ok {
				out = append(out, strings.Split(rest, "&")[0])
			}
		}
		return strings.Join(out, " ")
	}
	for name, want := range map[string]string{
		"all_proxies.txt":          "slow.example inside.example fast.example 192.0.2.4",
		"censorship_resistant.txt": "slow.example inside.example",
		"sorted_by_latency.txt":    "fast.example 192.0.2.4 inside.example slow.example",
		"by_country/IR.txt":        "inside.example",
		"by_country/XX.txt":        "192.0.2.4",
	} {
		if got := servers(name); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "by_country", "FR.txt")); err == nil {
		t.Error("the file of a country without proxies is still there")
	}
	var back Dataset
	b, err := os.ReadFile(filepath.Join(dir, "proxies.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &back); err != nil || back.Rounds != 3 || len(back.Proxies) != 4 {
		t.Errorf("proxies.json cannot be read back: %v", err)
	}
}
