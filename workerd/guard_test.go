package workerd

import (
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/dply-io/workerkit/config"
)

func fakeDNS(m map[string][]string) func(string) ([]net.IP, error) {
	return func(h string) ([]net.IP, error) {
		var out []net.IP
		for _, s := range m[h] {
			out = append(out, net.ParseIP(s))
		}
		if out == nil {
			return nil, fmt.Errorf("no such host")
		}
		return out, nil
	}
}

func TestGuardRefusesNonPublic(t *testing.T) {
	g := &HyperdriveGuard{Lookup: fakeDNS(map[string][]string{
		"db.example.com":   {"93.184.216.34"},
		"rebind.evil.test": {"127.0.0.1"},
		"mixed.evil.test":  {"93.184.216.34", "10.0.0.5"},
		"meta.evil.test":   {"169.254.169.254"},
		"v6.example.com":   {"2606:2800:220:1:248:1893:25c8:1946"},
	})}
	for _, host := range []string{
		"127.0.0.1", "127.1.2.3", "10.0.0.1", "172.16.5.5", "172.31.255.255", "192.168.1.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "0.1.2.3", "224.0.0.1", "255.255.255.255", "240.0.0.1", "198.18.0.1",
		"::1", "::", "fd00::1", "fc00::1", "fe80::1", "ff02::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254", "64:ff9b::7f00:1",
		"rebind.evil.test", "mixed.evil.test", "meta.evil.test", "nonexistent.invalid",
	} {
		if ip, err := g.Check(host, "5432"); err == nil {
			t.Errorf("%s allowed (would connect to %s)", host, ip)
		}
	}
	for host, want := range map[string]string{"db.example.com": "93.184.216.34", "93.184.216.34": "93.184.216.34", "v6.example.com": "2606:2800:220:1:248:1893:25c8:1946"} {
		if ip, err := g.Check(host, "5432"); err != nil || ip != want {
			t.Errorf("%s: %q %v", host, ip, err)
		}
	}
}

func TestGuardAllowlist(t *testing.T) {
	dns := fakeDNS(map[string][]string{"base-proxy.dply-base.svc": {"10.96.4.7"}, "other.svc": {"10.96.9.9"}})
	g := &HyperdriveGuard{Lookup: dns, Allowed: []string{"10.96.4.7:6432", "10.50.0.0/16:5432", "base-proxy.dply-base.svc:6432"}}
	for _, c := range []struct {
		host, port string
		ok         bool
	}{
		{"10.96.4.7", "6432", true},
		{"10.96.4.7", "5432", false}, // only through that port
		{"10.96.4.7", "6379", false}, // not Valkey on the same address
		{"10.50.3.3", "5432", true},
		{"10.50.3.3", "6379", false},
		{"base-proxy.dply-base.svc", "6432", true},
		{"base-proxy.dply-base.svc", "22", false},
		{"other.svc", "6432", false},
		{"10.96.4.8", "6432", false},
		{"127.0.0.1", "6432", false},
	} {
		if _, err := g.Check(c.host, c.port); (err == nil) != c.ok {
			t.Errorf("%s:%s allowed=%v, want %v", c.host, c.port, err == nil, c.ok)
		}
	}
	if (&HyperdriveGuard{Lookup: dns}).allowed("10.96.4.7", "6432", net.ParseIP("10.96.4.7")) {
		t.Error("an empty allowlist allowed something")
	}
}

func TestRenderPinsTheCheckedAddress(t *testing.T) {
	c := &config.Config{Name: "w", CompatDate: "2025-01-01", Vars: map[string]string{}, Hyperdrive: []config.Hyperdrive{{Binding: "DB"}, {Binding: "BAD"}, {Binding: "META"}}}
	g := &HyperdriveGuard{Lookup: fakeDNS(map[string][]string{"db.example.com": {"93.184.216.34"}, "evil.test": {"10.1.1.1"}})}
	out := Render(Params{Config: c, Script: "worker.js", Listen: "127.0.0.1:1", Gateway: "g", Token: "t", Guard: g, Hyperdrive: map[string]string{
		"DB": "postgres://u:p@db.example.com:5432/app", "BAD": "postgres://u:p@evil.test/app", "META": "postgres://u:p@169.254.169.254:80/x"}})
	if !strings.Contains(out, `address = "93.184.216.34:5432", tcp = (tlsOptions = (trustBrowserCas = true), certificateHost = "db.example.com")`) {
		t.Errorf("address not pinned, or TLS host lost:\n%s", out)
	}
	if strings.Contains(out, "10.1.1.1") || strings.Contains(out, "169.254.169.254:80") || strings.Contains(out, "evil.test:") {
		t.Errorf("a blocked address reached the config:\n%s", out)
	}
	if strings.Count(out, "is not configured") != 2 {
		t.Errorf("blocked bindings should be unconfigured:\n%s", out)
	}
}
