// Package scope is ARTEX Lite Hornet's frozen-set scope gate.
//
// Lite Hornet removes per-dial scope friction: targets are declared and resolved
// ONCE at engagement start (Freeze), their addresses pinned into an immutable
// frozen set, then the planner-worker loop runs ungated within that set. A target
// not in the frozen set is unreachable.
//
// Key differences from ARTEX Lite:
// - Scope resolution happens once upfront, not per-dial
// - Dials within the frozen set are fast membership checks, no DNS re-resolution
// - Undeclared targets stay blocked (not in frozen set = denied)
// - The sandbox remains as the egress boundary, but the frozen set is the in-binary guarantee
package scope

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
)

// Mode is the engagement mode.
type Mode string

const (
	// ModeEngagement is testing of real, authorized targets.
	ModeEngagement Mode = "engagement"
	// ModeLab is testing of a local lab: loopback and private addresses only.
	ModeLab Mode = "lab"
)

// Spec is the scope as written in artex-lite.toml.
type Spec struct {
	Mode    Mode
	Include []string // CIDR, IP, host name, or *.domain (subdomains only)
	Exclude []string // same forms; exclude always wins
}

// Resolver looks up host addresses. *net.Resolver satisfies it.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Decision is the gate's answer for one target during the upfront freeze.
type Decision struct {
	Target  string       // the target as given
	Host    string       // normalized host
	Allowed bool         // final answer
	Reason  string       // why, in one line
	Addrs   []netip.Addr // approved addresses; these go into the frozen set
}

func (d Decision) String() string {
	verdict := "DENY "
	if d.Allowed {
		verdict = "ALLOW"
	}
	if len(d.Addrs) == 0 {
		return fmt.Sprintf("%s %s: %s", verdict, d.Target, d.Reason)
	}
	addrs := make([]string, len(d.Addrs))
	for i, a := range d.Addrs {
		addrs[i] = a.String()
	}
	return fmt.Sprintf("%s %s: %s [%s]", verdict, d.Target, d.Reason, strings.Join(addrs, ", "))
}

type ruleSet struct {
	nets  []netip.Prefix
	hosts map[string]bool
	wild  []string // ".example.com" suffixes
}

func (r ruleSet) empty() bool { return len(r.nets) == 0 && len(r.hosts) == 0 && len(r.wild) == 0 }

func (r ruleSet) matchHost(h string) bool {
	if r.hosts[h] {
		return true
	}
	for _, suf := range r.wild {
		if strings.HasSuffix(h, suf) {
			return true
		}
	}
	return false
}

func (r ruleSet) matchAddr(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range r.nets {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// FrozenSet is an immutable set of approved addresses, resolved once at engagement start.
type FrozenSet struct {
	addrs map[netip.Addr]bool // the frozen approved addresses
	mu    sync.RWMutex        // protects reads (though set is immutable after creation)
}

// Contains reports whether addr is in the frozen set (fast membership check).
func (f *FrozenSet) Contains(addr netip.Addr) bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.addrs[addr.Unmap()]
}

// Addrs returns all addresses in the frozen set.
func (f *FrozenSet) Addrs() []netip.Addr {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]netip.Addr, 0, len(f.addrs))
	for a := range f.addrs {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Compare(out[j]) < 0
	})
	return out
}

// Gate enforces a Spec with a frozen-set model.
type Gate struct {
	mode     Mode
	include  ruleSet
	exclude  ruleSet
	resolver Resolver
	frozen   *FrozenSet // nil until Freeze is called
}

// ErrNoScope is returned when a Spec has no include rules.
var ErrNoScope = errors.New("scope has no include rules: nothing may be tested")

// ErrNotFrozen is returned when attempting operations that require a frozen set.
var ErrNotFrozen = errors.New("scope not frozen: call Freeze with declared targets first")

// New validates spec and returns a Gate. A nil resolver means net.DefaultResolver.
// The gate starts unfrozen; call Freeze with the declared targets.
func New(spec Spec, resolver Resolver) (*Gate, error) {
	mode := spec.Mode
	if mode == "" {
		mode = ModeEngagement
	}
	if mode != ModeEngagement && mode != ModeLab {
		return nil, fmt.Errorf("unknown scope mode %q (want %q or %q)", mode, ModeEngagement, ModeLab)
	}
	inc, err := parseRules(spec.Include)
	if err != nil {
		return nil, fmt.Errorf("include: %w", err)
	}
	if inc.empty() {
		return nil, ErrNoScope
	}
	exc, err := parseRules(spec.Exclude)
	if err != nil {
		return nil, fmt.Errorf("exclude: %w", err)
	}
	if mode == ModeLab {
		for _, p := range inc.nets {
			if !labPrefix(p) {
				return nil, fmt.Errorf("lab mode allows only loopback and private ranges; %s is not one", p)
			}
		}
	}
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	return &Gate{mode: mode, include: inc, exclude: exc, resolver: resolver}, nil
}

// Mode returns the gate's mode.
func (g *Gate) Mode() Mode { return g.mode }

// Freeze resolves the declared targets and pins their addresses into an immutable frozen set.
// This is called ONCE at engagement start. After freezing, dials to addresses in the set are
// allowed with no per-dial check; addresses not in the set are denied.
// Returns the frozen set and a slice of decisions for each target.
func (g *Gate) Freeze(ctx context.Context, targets []string) (*FrozenSet, []Decision, error) {
	if g.frozen != nil {
		return nil, nil, errors.New("scope already frozen")
	}

	decisions := make([]Decision, 0, len(targets))
	frozenAddrs := make(map[netip.Addr]bool)

	for _, target := range targets {
		d := g.checkTarget(ctx, target)
		decisions = append(decisions, d)
		if d.Allowed {
			for _, addr := range d.Addrs {
				frozenAddrs[addr.Unmap()] = true
			}
		}
	}

	g.frozen = &FrozenSet{addrs: frozenAddrs}
	return g.frozen, decisions, nil
}

// IsFrozen reports whether the gate has been frozen.
func (g *Gate) IsFrozen() bool {
	return g.frozen != nil
}

// FrozenSet returns the gate's frozen set, or ErrNotFrozen if not yet frozen.
func (g *Gate) FrozenSet() (*FrozenSet, error) {
	if g.frozen == nil {
		return nil, ErrNotFrozen
	}
	return g.frozen, nil
}

// checkTarget validates a single target during the freeze phase (upfront resolution).
// This is the same logic as ARTEX Lite's Check, but called only during Freeze.
func (g *Gate) checkTarget(ctx context.Context, target string) Decision {
	d := Decision{Target: target}
	host, err := normalizeHost(target)
	if err != nil {
		d.Reason = err.Error()
		return d
	}
	d.Host = host

	if ip, err := netip.ParseAddr(host); err == nil {
		return g.checkIP(d, ip.Unmap())
	}

	if g.exclude.matchHost(host) {
		d.Reason = "host matches an exclude rule"
		return d
	}
	byName := g.include.matchHost(host)

	addrs, err := g.resolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addrs) == 0 {
		d.Reason = "host does not resolve"
		return d
	}
	addrs = dedupe(addrs)
	for _, a := range addrs {
		if reason := g.addrDenied(a, byName); reason != "" {
			d.Reason = fmt.Sprintf("resolves to %s: %s", a, reason)
			return d
		}
	}
	d.Allowed = true
	d.Addrs = addrs
	if byName {
		d.Reason = "host matches an include rule"
	} else {
		d.Reason = "every address is inside an included range"
	}
	return d
}

// CheckPrefix decides whether a whole address range may be targeted (for scanners).
func (g *Gate) CheckPrefix(p netip.Prefix) Decision {
	p = p.Masked()
	d := Decision{Target: p.String(), Host: p.String()}
	for _, x := range g.exclude.nets {
		if x.Overlaps(p) {
			d.Reason = "range overlaps an exclude rule (" + x.String() + ")"
			return d
		}
	}
	for _, in := range g.include.nets {
		if in.Bits() <= p.Bits() && in.Contains(p.Addr()) {
			for _, m := range metadataAddrs {
				if p.Contains(m) && !in.Contains(m) {
					d.Reason = "range contains a metadata address"
					return d
				}
			}
			d.Allowed, d.Reason = true, "range is inside included range "+in.String()
			return d
		}
	}
	d.Reason = "range is not inside any included range"
	return d
}

func (g *Gate) checkIP(d Decision, ip netip.Addr) Decision {
	if reason := g.addrDenied(ip, false); reason != "" {
		d.Reason = reason
		return d
	}
	d.Allowed = true
	d.Addrs = []netip.Addr{ip}
	d.Reason = "address is inside an included range"
	return d
}

// addrDenied returns "" when a passes, otherwise the reason it is denied.
func (g *Gate) addrDenied(a netip.Addr, byName bool) string {
	a = a.Unmap()
	if v4, ok := embeddedIPv4(a); ok && !g.include.matchAddr(a) {
		if reason := g.addrDenied(v4, byName); reason != "" {
			return fmt.Sprintf("embeds %s, which is denied: %s", v4, reason)
		}
	}
	return g.addrDeniedOne(a, byName)
}

func (g *Gate) addrDeniedOne(a netip.Addr, byName bool) string {
	if g.exclude.matchAddr(a) {
		return "address matches an exclude rule"
	}
	inRange := g.include.matchAddr(a)
	if g.mode == ModeLab && !inward(a) {
		return "lab mode allows only loopback and private addresses"
	}
	if sensitive(a) && !inRange {
		return "metadata, link-local, multicast or unspecified address"
	}
	if inRange {
		return ""
	}
	if !byName {
		return "address is outside every included range"
	}
	if inward(a) && g.mode != ModeLab {
		return "host in scope by name but resolves inward; add a CIDR include rule to allow"
	}
	return ""
}

var metadataAddrs = []netip.Addr{
	netip.MustParseAddr("169.254.169.254"),
	netip.MustParseAddr("fd00:ec2::254"),
	netip.MustParseAddr("100.100.100.200"),
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func inward(a netip.Addr) bool {
	return a.IsLoopback() || a.IsPrivate() || cgnat.Contains(a)
}

var (
	nat64WellKnown = netip.MustParsePrefix("64:ff9b::/96")
	nat64Local     = netip.MustParsePrefix("64:ff9b:1::/48")
	sixToFour      = netip.MustParsePrefix("2002::/16")
)

func embeddedIPv4(a netip.Addr) (netip.Addr, bool) {
	if !a.Is6() || a.Is4In6() {
		return netip.Addr{}, false
	}
	b := a.As16()
	switch {
	case nat64WellKnown.Contains(a), nat64Local.Contains(a):
		return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}), true
	case sixToFour.Contains(a):
		return netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}), true
	}
	return netip.Addr{}, false
}

func sensitive(a netip.Addr) bool {
	for _, m := range metadataAddrs {
		if a == m {
			return true
		}
	}
	return a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() || a.IsMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsUnspecified() ||
		a == netip.MustParseAddr("255.255.255.255")
}

func labPrefix(p netip.Prefix) bool {
	a := p.Masked().Addr()
	last := lastAddr(p)
	ok := inward
	return ok(a) && ok(last)
}

func lastAddr(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().AsSlice()
	bits := p.Bits()
	for i := range b {
		for j := 0; j < 8; j++ {
			if i*8+j >= bits {
				b[i] |= 0x80 >> j
			}
		}
	}
	a, _ := netip.AddrFromSlice(b)
	return a
}

func parseRules(entries []string) (ruleSet, error) {
	rs := ruleSet{hosts: map[string]bool{}}
	for _, raw := range entries {
		e := strings.ToLower(strings.TrimSpace(raw))
		switch {
		case e == "":
			continue
		case strings.Contains(e, "://") || isURLish(e):
			return rs, fmt.Errorf("%q looks like a URL; write the host name only", raw)
		}
		if p, err := netip.ParsePrefix(e); err == nil {
			rs.nets = append(rs.nets, p.Masked())
			continue
		}
		if a, err := netip.ParseAddr(e); err == nil {
			a = a.Unmap()
			rs.nets = append(rs.nets, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		if strings.HasPrefix(e, "*.") {
			base := strings.TrimSuffix(e[2:], ".")
			if !validHostname(base) || !strings.Contains(base, ".") {
				return rs, fmt.Errorf("%q: wildcard must look like *.example.com", raw)
			}
			rs.wild = append(rs.wild, "."+base)
			continue
		}
		if strings.Contains(e, "*") {
			return rs, fmt.Errorf("%q: only a leading *. wildcard is supported", raw)
		}
		h := strings.TrimSuffix(e, ".")
		if !validHostname(h) {
			return rs, fmt.Errorf("%q is not a CIDR, an IP address or a host name", raw)
		}
		rs.hosts[h] = true
	}
	sort.Strings(rs.wild)
	return rs, nil
}

func isURLish(e string) bool {
	if strings.ContainsAny(e, "?#") {
		return true
	}
	if i := strings.Index(e, "/"); i >= 0 {
		if _, err := netip.ParsePrefix(e); err == nil {
			return false
		}
		return true
	}
	return false
}

func validHostname(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}

func normalizeHost(target string) (string, error) {
	t := strings.TrimSpace(target)
	if t == "" {
		return "", errors.New("empty target")
	}
	if strings.Contains(t, "://") || isURLish(t) {
		return "", errors.New("target must be a host, an IP address or host:port, not a URL")
	}
	if h, _, err := net.SplitHostPort(t); err == nil {
		t = h
	}
	t = strings.TrimSuffix(strings.Trim(strings.ToLower(t), "[]"), ".")
	if i := strings.IndexByte(t, '%'); i >= 0 {
		return "", errors.New("IPv6 zone identifiers are not allowed")
	}
	if _, err := netip.ParseAddr(t); err == nil {
		return t, nil
	}
	if numericHost(t) {
		return "", fmt.Errorf("%q is a non-standard way of writing an IP address; write it as a dotted quad", target)
	}
	if !validHostname(t) {
		return "", fmt.Errorf("%q is not a valid host name", target)
	}
	return t, nil
}

func numericHost(h string) bool {
	for _, label := range strings.Split(h, ".") {
		l := strings.TrimPrefix(label, "0x")
		if l == "" {
			if label == "0x" {
				continue
			}
			return false
		}
		hex := label != l
		for _, c := range l {
			if !(c >= '0' && c <= '9' || hex && (c >= 'a' && c <= 'f')) {
				return false
			}
		}
	}
	return true
}

func dedupe(in []netip.Addr) []netip.Addr {
	seen := map[netip.Addr]bool{}
	out := make([]netip.Addr, 0, len(in))
	for _, a := range in {
		a = a.Unmap()
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	return out
}
