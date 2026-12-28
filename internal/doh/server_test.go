package doh

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func sampleDNSQuery() []byte {
	// Minimal 12-byte header + tiny question payload.
	return []byte{
		0x12, 0x34, 0x01, 0x00,
		0x00, 0x01, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
		0x07, 'd', 'i', 's', 'c', 'o', 'r', 'd',
		0x03, 'c', 'o', 'm', 0x00,
		0x00, 0x01, 0x00, 0x01,
	}
}

func sampleDNSResponse(idHi, idLo byte) []byte {
	return []byte{
		idHi, idLo, 0x81, 0x80,
		0x00, 0x01, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}
}

func TestDoHServerForwardsAndFallsBack(t *testing.T) {
	primaryCalls := 0
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryCalls++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer primary.Close()

	fallbackCalls := 0
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallbackCalls++
		if r.Header.Get("Content-Type") != "application/dns-message" {
			t.Errorf("yanlış Content-Type: %s", r.Header.Get("Content-Type"))
		}
		q, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(sampleDNSResponse(q[0], q[1]))
	}))
	defer fallback.Close()

	srv := &Server{
		ListenAddr: "127.0.0.1:0",
		Upstreams:  []string{primary.URL, fallback.URL},
		HTTPClient: fallback.Client(),
	}

	ctx := context.Background()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("Start hatası: %v", err)
	}
	defer srv.Stop()

	if !srv.IsRunning() || srv.Addr() == "" {
		t.Fatal("sunucu çalışıyor görünmeli")
	}

	conn, err := net.DialTimeout("udp", srv.Addr(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	// Send malformed short packet first — server must ignore without crashing.
	_, _ = conn.Write([]byte{0x01, 0x02, 0x03})

	// Send valid query — must fall back to secondary upstream and respond.
	q := sampleDNSQuery()
	if _, err := conn.Write(q); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("UDP yanıtı alınamadı: %v", err)
	}
	if n < 12 || buf[0] != q[0] || buf[1] != q[1] {
		t.Fatalf("beklenmeyen DNS yanıtı: len=%d bytes=%x", n, buf[:n])
	}
	if primaryCalls == 0 || fallbackCalls == 0 {
		t.Fatalf("primary ve fallback çağrılmalıydı: primary=%d fallback=%d", primaryCalls, fallbackCalls)
	}

	srv.Stop()
	// Second Stop must be idempotent.
	srv.Stop()
	if srv.IsRunning() {
		t.Fatal("Stop sonrası sunucu durmalı")
	}
}

func TestDoHForwardRejectsInvalidPackets(t *testing.T) {
	srv := NewServer("127.0.0.1:0")
	if _, err := srv.Forward(context.Background(), []byte{0x01, 0x02}); err == nil {
		t.Fatal("kısa DNS paketi reddedilmeliydi")
	}
	if _, err := srv.Forward(context.Background(), make([]byte, maxDNSPacketSize+1)); err == nil {
		t.Fatal("aşırı büyük DNS paketi reddedilmeliydi")
	}
}
