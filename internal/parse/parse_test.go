package parse

import "testing"

func TestLineFormats(t *testing.T) {
	cases := []struct {
		name string
		line string
		want int // expected parsed proxies
	}{
		{"tg link", "tg://proxy?server=1.2.3.4&port=443&secret=ee" + hex32() + "6578616d706c652e636f6d", 1},
		{"tme link", "https://t.me/proxy?server=host.example&port=8888&secret=" + hex32(), 1},
		{"triplet colon", "1.2.3.4:443:" + hex32(), 1},
		{"triplet space", "host.example 443 dd" + hex32(), 1},
		{"base64 link", "tg://proxy?server=host.example&port=443&secret=7gEjRWeJq83vASNFZ4mrze9leGFtcGxlLmNvbQ", 1},
		{"comment", "# just a comment", 0},
		{"junk", "this is not a proxy", 0},
		{"short secret", "1.2.3.4:443:abcd", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Line(c.line)
			if len(got) != c.want {
				t.Fatalf("Line(%q) = %d proxies, want %d", c.line, len(got), c.want)
			}
		})
	}
}

func TestLineParsesFields(t *testing.T) {
	got := Line("https://t.me/proxy?server=host.example&port=8888&secret=" + hex32())
	if len(got) != 1 {
		t.Fatalf("got %d proxies", len(got))
	}
	p := got[0]
	if p.Server != "host.example" || p.Port != 8888 {
		t.Fatalf("bad fields: %+v", p)
	}
	if p.Type != "plain" {
		t.Fatalf("type = %q, want plain", p.Type)
	}
}

func TestTextDedupes(t *testing.T) {
	body := "1.2.3.4:443:" + hex32() + "\n" + "1.2.3.4:443:" + hex32() + "\n"
	if got := Text(body); len(got) != 1 {
		t.Fatalf("Text dedupe = %d, want 1", len(got))
	}
}

// hex32 returns a 32-char hex secret.
func hex32() string { return "0123456789abcdef0123456789abcdef" }

func TestSecretForms(t *testing.T) {
	want := "ee" + hex32() + "6578616d706c652e636f6d"
	for _, s := range []string{want, "EE" + hex32() + "6578616D706C652E636F6D", "7gEjRWeJq83vASNFZ4mrze9leGFtcGxlLmNvbQ", "7gEjRWeJq83vASNFZ4mrze9leGFtcGxlLmNvbQ=="} {
		if got := hexSecret(s); got != want {
			t.Errorf("%q became %q", s, got)
		}
	}
	if got := hexSecret("3QEjRWeJq83vASNFZ4mrze8"); got != "dd"+hex32() {
		t.Errorf("dd in base64 became %q", got)
	}
	if len(Line("tg://proxy?server=h.example&port=443&secret=hello-this-is-no-secret-at-all")) != 0 {
		t.Error("plain words were taken for a secret")
	}
}

func TestMoreForms(t *testing.T) {
	const want = "0123456789abcdef0123456789abcdef"
	for name, line := range map[string]string{
		"without https":      "join t.me/proxy?server=a.example&port=443&secret=" + want,
		"telegram.me":        "https://telegram.me/proxy?server=a.example&port=443&secret=" + want,
		"plain key, base64":  "tg://proxy?server=a.example&port=443&secret=ASNFZ4mrze8BI0VniavN7w",
		"plain key, padding": "tg://proxy?server=a.example&port=443&secret=ASNFZ4mrze8BI0VniavN7w==",
	} {
		if got := Line(line); len(got) != 1 || got[0].Secret != want || got[0].Server != "a.example" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for _, line := range []string{"https://not-t.me.example/proxy?server=a.example&port=443&secret=" + want[:30], "tg://proxy?server=a.example&port=443&secret=ASNFZ4mrze8"} {
		if got := Line(line); len(got) != 0 {
			t.Errorf("%s was accepted: %+v", line, got)
		}
	}
}
