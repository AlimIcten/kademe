package probe

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/netip"
	"testing"
	"time"
)

type fakeResolver struct {
	ips []net.IPAddr
	err error
}

func (f fakeResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	return f.ips, f.err
}

func startLocalTLSServer(t *testing.T) (string, func()) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	cert := tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.(*tls.Conn).Handshake()
			_ = conn.Close()
		}
	}()
	return ln.Addr().String(), func() {
		_ = ln.Close()
		<-done
	}
}

func TestIsBogusPublicIP(t *testing.T) {
	bogus := []string{
		"0.0.0.0",
		"127.0.0.1",
		"10.0.0.1",
		"172.16.0.10",
		"192.168.1.1",
		"::1",
		"::",
		"fe80::1",
		"fc00::1",
		"::ffff:127.0.0.1",
	}
	for _, s := range bogus {
		addr := netip.MustParseAddr(s)
		if !IsBogusPublicIP(addr) {
			t.Errorf("%s engelli/yerel olarak işaretlenmeliydi", s)
		}
	}

	valid := []string{"1.1.1.1", "162.159.135.232", "2606:4700:4700::1111"}
	for _, s := range valid {
		addr := netip.MustParseAddr(s)
		if IsBogusPublicIP(addr) {
			t.Errorf("%s geçerli genel IP olmalıydı", s)
		}
	}
}

func TestTLSProberValidServer(t *testing.T) {
	addr, stop := startLocalTLSServer(t)
	defer stop()

	p := &TLSProber{
		Timeout:             0, // Verify zero timeout clamps to default cleanly.
		AllowPrivateForTest: true,
		TLSConfig:           &tls.Config{InsecureSkipVerify: true},
	}

	res := p.CheckAll(context.Background(), []string{addr})
	if !res.OK {
		t.Fatalf("yerel TLS sunucusuna ulaşılmalıydı: %+v", res.Targets)
	}
	if len(res.Targets) != 1 || !res.Targets[0].Reachable {
		t.Fatalf("hedef erişilebilir olmalıydı: %+v", res.Targets)
	}
}

func TestTLSProberRejectsSinkholeIP(t *testing.T) {
	sinkholes := []string{"127.0.0.1", "0.0.0.0", "192.168.1.1"}
	for _, ip := range sinkholes {
		p := &TLSProber{
			Timeout:  2 * time.Second,
			Resolver: fakeResolver{ips: []net.IPAddr{{IP: net.ParseIP(ip)}}},
		}
		res := p.CheckAll(context.Background(), []string{"discord.com:443"})
		if res.OK {
			t.Fatalf("sinkhole IP %s reddedilmeliydi", ip)
		}
		if res.Targets[0].Reachable {
			t.Fatalf("sinkhole IP %s erişilebilir dönmemeliydi", ip)
		}
	}
}

func TestTLSProberEmptyTargetsAndCanceledContext(t *testing.T) {
	p := NewTLSProber(-5 * time.Second) // negative timeout clamped
	if got := p.CheckAll(context.Background(), nil); got.OK {
		t.Fatal("boş hedef listesi OK=false dönmeli")
	}
	if got := p.CheckAll(context.Background(), []string{"", "   "}); got.OK {
		t.Fatal("yalnızca boşluk içeren hedefler OK=false dönmeli")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got := p.CheckAll(ctx, []string{"1.1.1.1:443"})
	if got.OK || got.Targets[0].Reachable {
		t.Fatalf("iptal edilmiş bağlam başarısız dönmeli: %+v", got)
	}
}

func TestTLSProberClosedPortFails(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	p := &TLSProber{
		Timeout:             1 * time.Second,
		AllowPrivateForTest: true,
	}
	res := p.CheckAll(context.Background(), []string{addr})
	if res.OK {
		t.Fatalf("kapalı port başarısız olmalıydı: %+v", res)
	}
}
