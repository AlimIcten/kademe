package doh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	// DefaultPrimaryURL is Cloudflare's DNS-over-HTTPS endpoint (IP avoids circular DNS).
	DefaultPrimaryURL = "https://1.1.1.1/dns-query"
	// DefaultFallbackURL is Quad9's DNS-over-HTTPS fallback endpoint.
	DefaultFallbackURL = "https://9.9.9.9/dns-query"

	minDNSPacketSize = 12
	maxDNSPacketSize = 4096
)

// Server is a lightweight UDP DNS-to-DoH forwarding proxy.
type Server struct {
	ListenAddr string
	Upstreams  []string
	HTTPClient *http.Client

	mu      sync.Mutex
	conn    net.PacketConn
	running bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// NewServer constructs a DoH proxy with Cloudflare primary and Quad9 fallback endpoints.
func NewServer(listenAddr string) *Server {
	if listenAddr == "" {
		listenAddr = "127.0.0.1:53"
	}
	return &Server{
		ListenAddr: listenAddr,
		Upstreams:  []string{DefaultPrimaryURL, DefaultFallbackURL},
		HTTPClient: &http.Client{
			Timeout: 4 * time.Second,
		},
	}
}

// Start binds the UDP socket and begins forwarding DNS queries concurrently.
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return nil
	}
	if len(s.Upstreams) == 0 {
		return errors.New("DoH sunucu adresi tanımlanmadı")
	}
	if s.HTTPClient == nil {
		s.HTTPClient = &http.Client{Timeout: 4 * time.Second}
	}

	addr := s.ListenAddr
	if addr == "" {
		addr = "127.0.0.1:53"
	}

	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return fmt.Errorf("yerel DNS portu (%s) açılamadı: %w", addr, err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	s.conn = pc
	s.cancel = cancel
	s.running = true

	s.wg.Add(1)
	go s.serve(runCtx, pc)
	return nil
}

// Addr returns the bound local address when running, or empty string otherwise.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return ""
	}
	return s.conn.LocalAddr().String()
}

// IsRunning reports whether the proxy loop is active.
func (s *Server) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Stop closes the UDP socket and waits for active forwarding goroutines to exit.
func (s *Server) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	cancel := s.cancel
	conn := s.conn
	s.cancel = nil
	s.conn = nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}
	s.wg.Wait()
}

func (s *Server) serve(ctx context.Context, pc net.PacketConn) {
	defer s.wg.Done()
	buf := make([]byte, maxDNSPacketSize)

	for {
		n, clientAddr, err := pc.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if n < minDNSPacketSize || n > maxDNSPacketSize {
			// Ignore malformed or truncated packets safely.
			continue
		}

		query := make([]byte, n)
		copy(query, buf[:n])

		s.wg.Add(1)
		go func(q []byte, dst net.Addr) {
			defer s.wg.Done()
			resp, qErr := s.Forward(ctx, q)
			if qErr != nil || len(resp) < minDNSPacketSize {
				return
			}
			_, _ = pc.WriteTo(resp, dst)
		}(query, clientAddr)
	}
}

// Forward sends a raw DNS wire-format query to configured DoH upstreams in order.
func (s *Server) Forward(ctx context.Context, query []byte) ([]byte, error) {
	if len(query) < minDNSPacketSize {
		return nil, errors.New("geçersiz DNS paketi: çok kısa")
	}
	if len(query) > maxDNSPacketSize {
		return nil, errors.New("geçersiz DNS paketi: çok büyük")
	}

	client := s.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}

	var lastErr error
	for _, upstream := range s.Upstreams {
		respBody, err := postDoH(ctx, client, upstream, query)
		if err == nil && len(respBody) >= minDNSPacketSize {
			return respBody, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = errors.New("DoH yanıtı geçersiz veya eksik")
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if lastErr == nil {
		lastErr = errors.New("hiçbir DoH sunucusu yanıt vermedi")
	}
	return nil, lastErr
}

func postDoH(ctx context.Context, client *http.Client, endpoint string, query []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DoH HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDNSPacketSize+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxDNSPacketSize {
		return nil, errors.New("DoH yanıtı sınırı aşıyor")
	}
	return body, nil
}
