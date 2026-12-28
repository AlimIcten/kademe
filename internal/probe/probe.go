package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/AlimIcten/kademe/internal/model"
)

const defaultTimeout = 4 * time.Second

// Resolver abstracts DNS lookup for unit testing.
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Prober checks real reachability (DNS + TCP + TLS handshake) for target endpoints.
type Prober interface {
	CheckAll(ctx context.Context, targets []string) model.ProbeSummary
}

// TLSProber performs DNS lookup, sinkhole IP filtering, and TLS handshake verification.
type TLSProber struct {
	Timeout            time.Duration
	Resolver           Resolver
	AllowPrivateForTest bool
	TLSConfig          *tls.Config
}

// NewTLSProber returns a ready-to-use prober with safe default timeouts.
func NewTLSProber(timeout time.Duration) *TLSProber {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return &TLSProber{
		Timeout:  timeout,
		Resolver: net.DefaultResolver,
	}
}

// CheckAll verifies every target concurrently and returns a summary.
// OK is true only when at least one non-empty target is provided and all succeed.
func (p *TLSProber) CheckAll(ctx context.Context, targets []string) model.ProbeSummary {
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	resolver := p.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}

	cleaned := make([]string, 0, len(targets))
	for _, t := range targets {
		trimmed := strings.TrimSpace(t)
		if trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}

	summary := model.ProbeSummary{
		OK:        false,
		Targets:   make([]model.TargetResult, len(cleaned)),
		CheckedAt: time.Now(),
	}
	if len(cleaned) == 0 {
		return summary
	}

	var wg sync.WaitGroup
	for i, target := range cleaned {
		wg.Add(1)
		go func(idx int, addr string) {
			defer wg.Done()
			summary.Targets[idx] = p.checkOne(ctx, resolver, timeout, addr)
		}(i, target)
	}
	wg.Wait()

	allOK := true
	for _, r := range summary.Targets {
		if !r.Reachable {
			allOK = false
			break
		}
	}
	summary.OK = allOK
	return summary
}

func (p *TLSProber) checkOne(ctx context.Context, resolver Resolver, timeout time.Duration, target string) model.TargetResult {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		host = target
		port = "443"
	}
	host = strings.TrimSpace(host)
	res := model.TargetResult{Host: host}
	if host == "" {
		res.Error = "boş adres"
		return res
	}

	if err := ctx.Err(); err != nil {
		res.Error = "iptal edildi"
		return res
	}

	start := time.Now()
	opCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var dialIP string
	if parsed, parseErr := netip.ParseAddr(host); parseErr == nil {
		if !p.AllowPrivateForTest && IsBogusPublicIP(parsed) {
			res.ResolvedIP = parsed.String()
			res.Error = "engellenen/yerel IP döndü"
			return res
		}
		dialIP = parsed.String()
		res.ResolvedIP = dialIP
	} else {
		ips, err := resolver.LookupIPAddr(opCtx, host)
		if err != nil {
			res.Error = fmt.Sprintf("DNS çözülemedi: %v", compactErr(err))
			return res
		}
		if len(ips) == 0 {
			res.Error = "DNS kaydı boş döndü"
			return res
		}

		// Find first valid non-sinkhole IP.
		var validIP string
		var rejectedIP string
		for _, ipAddr := range ips {
			addr, ok := netip.AddrFromSlice(ipAddr.IP)
			if !ok {
				continue
			}
			addr = addr.Unmap()
			if !p.AllowPrivateForTest && IsBogusPublicIP(addr) {
				if rejectedIP == "" {
					rejectedIP = addr.String()
				}
				continue
			}
			validIP = addr.String()
			break
		}
		if validIP == "" {
			res.ResolvedIP = rejectedIP
			res.Error = fmt.Sprintf("yönlendirilmiş/engelli IP (%s)", rejectedIP)
			return res
		}
		dialIP = validIP
		res.ResolvedIP = dialIP
	}

	tlsCfg := &tls.Config{
		ServerName: host,
		MinVersion: tls.VersionTLS12,
	}
	if p.TLSConfig != nil {
		tlsCfg = p.TLSConfig.Clone()
		if tlsCfg.ServerName == "" {
			tlsCfg.ServerName = host
		}
	}

	dialer := &net.Dialer{Timeout: timeout}
	conn, err := tls.DialWithDialer(dialer, "tcp", net.JoinHostPort(dialIP, port), tlsCfg)
	if err != nil {
		// Respect outer cancellation cleanly.
		if errors.Is(ctx.Err(), context.Canceled) {
			res.Error = "iptal edildi"
		} else {
			res.Error = fmt.Sprintf("bağlantı başarısız: %v", compactErr(err))
		}
		return res
	}
	_ = conn.Close()

	res.Reachable = true
	res.LatencyMs = time.Since(start).Milliseconds()
	return res
}

// IsBogusPublicIP reports whether an IP is unspecified, loopback, or RFC1918/link-local/ULA,
// which Turkish ISPs frequently return as DNS sinkholes for blocked sites.
func IsBogusPublicIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() {
		return true
	}
	if addr.IsUnspecified() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() {
		return true
	}
	if addr.IsPrivate() {
		return true
	}
	return false
}

func compactErr(err error) string {
	s := err.Error()
	if len(s) > 120 {
		return s[:117] + "..."
	}
	return s
}
