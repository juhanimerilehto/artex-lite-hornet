package scope

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
)

// DeniedError is returned by DialContext when attempting to dial an address
// not in the frozen set.
type DeniedError struct {
	Addr   netip.Addr
	Reason string
}

func (e *DeniedError) Error() string {
	return fmt.Sprintf("scope: %s not in frozen set: %s", e.Addr, e.Reason)
}

// IsDenied reports whether err is a scope denial.
func IsDenied(err error) bool {
	var d *DeniedError
	return errors.As(err, &d)
}

// DialContext returns a dial function for http.Transport and similar users.
// In lite-hornet, this performs a FAST membership check against the frozen set
// with NO per-dial DNS resolution. An address not in the frozen set is denied.
// A nil base means a zero net.Dialer.
func (g *Gate) DialContext(base *net.Dialer) func(ctx context.Context, network, address string) (net.Conn, error) {
	if base == nil {
		base = &net.Dialer{}
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, portStr, err := net.SplitHostPort(address)
		if err != nil {
			return nil, fmt.Errorf("scope: %w", err)
		}
		port, err := strconv.ParseUint(portStr, 10, 16)
		if err != nil {
			return nil, fmt.Errorf("scope: bad port %q", portStr)
		}

		// Lite Hornet: check the frozen set, not live DNS
		if g.frozen == nil {
			return nil, fmt.Errorf("scope: not frozen (call Freeze with declared targets first)")
		}

		// Parse the address (could be IP or hostname)
		var addrsToTry []netip.Addr
		if ip, err := netip.ParseAddr(host); err == nil {
			// Direct IP address: check frozen set
			ip = ip.Unmap()
			if !g.frozen.Contains(ip) {
				return nil, &DeniedError{Addr: ip, Reason: "not declared at engagement start"}
			}
			addrsToTry = []netip.Addr{ip}
		} else {
			// Hostname: resolve it and check each address against frozen set
			// Note: We DO resolve here, but only to pick which frozen address to use
			// The frozen set membership is what matters, not the current DNS answer
			resolved, err := g.resolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(resolved) == 0 {
				return nil, fmt.Errorf("scope: hostname %q does not resolve: %w", host, err)
			}
			// Try addresses that are in the frozen set
			for _, a := range resolved {
				a = a.Unmap()
				if g.frozen.Contains(a) {
					addrsToTry = append(addrsToTry, a)
				}
			}
			if len(addrsToTry) == 0 {
				return nil, &DeniedError{
					Addr:   resolved[0].Unmap(),
					Reason: fmt.Sprintf("hostname %q resolves to addresses not in frozen set", host),
				}
			}
		}

		// Dial the frozen addresses (fast path, no gate check per dial)
		var lastErr error
		for _, a := range addrsToTry {
			if !familyOK(network, a) {
				continue
			}
			conn, err := base.DialContext(ctx, network, netip.AddrPortFrom(a, uint16(port)).String())
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("scope: no suitable %s address for %s", network, host)
		}
		return nil, lastErr
	}
}

func familyOK(network string, a netip.Addr) bool {
	switch network {
	case "tcp4", "udp4":
		return a.Is4()
	case "tcp6", "udp6":
		return a.Is6()
	default:
		return true
	}
}
