package workerd

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// HyperdriveGuard decides which database addresses a tenant's Hyperdrive binding may reach.
// A Hyperdrive service is a raw TCP path out of the worker's pod, so without a guard a
// tenant could point it at loopback, the node's metadata service, the engine API, Valkey
// or the Kubernetes API. The guard resolves the host name, refuses every address that is
// not public (loopback, RFC 1918, CGNAT, link-local, unique-local, unspecified, multicast,
// reserved), and returns the address to connect to so the name is not resolved again
// later (a DNS rebind cannot swap in a private one).
//
// Allowed lists exceptions an operator trusts, such as the dply base proxy's internal
// address. Each entry is "CIDR", "CIDR:port", "host" or "host:port"; with a port the
// exception holds for that port only. The default (nil) allows nothing private.
type HyperdriveGuard struct {
	Allowed []string
	Lookup  func(host string) ([]net.IP, error) // default: the system resolver, 3 s
}

// GuardFromEnv reads HYPERDRIVE_ALLOWED, a comma-separated Allowed list.
func GuardFromEnv() *HyperdriveGuard {
	g := &HyperdriveGuard{}
	for _, e := range strings.Split(os.Getenv("HYPERDRIVE_ALLOWED"), ",") {
		if e = strings.TrimSpace(e); e != "" {
			g.Allowed = append(g.Allowed, e)
		}
	}
	return g
}

var blockedNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "64:ff9b::/96", "2001:db8::/32",
	} {
		_, n, _ := net.ParseCIDR(c)
		out = append(out, n)
	}
	return out
}()

// blocked reports whether ip is not a public unicast address.
func blocked(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || !ip.IsGlobalUnicast() {
		return true
	}
	for _, n := range blockedNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// allowed reports whether the operator allowlist covers host:port reaching ip.
func (g *HyperdriveGuard) allowed(host, port string, ip net.IP) bool {
	for _, e := range g.Allowed {
		spec, ePort := e, ""
		if _, p, err := net.SplitHostPort(e); err == nil && !strings.Contains(e, "/") {
			spec, ePort = strings.TrimSuffix(e, ":"+p), p
		} else if i := strings.LastIndex(e, ":"); i > 0 && strings.Contains(e, "/") {
			spec, ePort = e[:i], e[i+1:]
		}
		if ePort != "" && ePort != port {
			continue
		}
		if _, n, err := net.ParseCIDR(spec); err == nil {
			if n.Contains(ip) {
				return true
			}
		} else if a := net.ParseIP(spec); a != nil {
			if a.Equal(ip) {
				return true
			}
		} else if strings.EqualFold(strings.Trim(spec, "[]"), host) {
			return true
		}
	}
	return false
}

// Check resolves host and returns the IP to connect to. It fails when any address the
// name resolves to is blocked and not allowed: a name with one public and one private
// record is refused, not trusted to resolve the public way.
func (g *HyperdriveGuard) Check(host, port string) (string, error) {
	host = strings.Trim(host, "[]")
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		lookup := g.Lookup
		if lookup == nil {
			lookup = func(h string) ([]net.IP, error) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				return net.DefaultResolver.LookupIP(ctx, "ip", h)
			}
		}
		var err error
		if ips, err = lookup(host); err != nil || len(ips) == 0 {
			return "", fmt.Errorf("cannot resolve %s", host)
		}
	}
	pick := ips[0]
	for _, ip := range ips {
		if blocked(ip) && !g.allowed(host, port, ip) {
			return "", fmt.Errorf("%s resolves to a private or internal address, which Hyperdrive does not connect to", host)
		}
		if ip.To4() != nil && pick.To4() == nil {
			pick = ip // prefer IPv4
		}
	}
	return pick.String(), nil
}
