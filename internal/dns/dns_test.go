package dns

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsBackupSerialization(t *testing.T) {
	orig := WindowsBackup{
		Mode: "native-doh",
		Adapters: []AdapterBackup{
			{Alias: "Wi-Fi", IsDHCP: true},
			{Alias: "Ethernet", IsDHCP: false, ServersIPv4: []string{"192.168.1.1", "8.8.8.8"}},
		},
	}
	raw, err := json.Marshal(orig)
	if err != nil {
		t.Fatal(err)
	}
	var got WindowsBackup
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Mode != "native-doh" || len(got.Adapters) != 2 {
		t.Fatalf("yedek serileştirme hatası: %+v", got)
	}
	if !got.Adapters[0].IsDHCP || got.Adapters[1].IsDHCP {
		t.Fatalf("DHCP/statik ayrımı bozuldu: %+v", got.Adapters)
	}
	if len(got.Adapters[1].ServersIPv4) != 2 || got.Adapters[1].ServersIPv4[0] != "192.168.1.1" {
		t.Fatalf("statik DNS listesi bozuldu: %+v", got.Adapters[1])
	}
}

func TestLinuxDropInConfigHelper(t *testing.T) {
	content := RenderDropInConfig()
	if !strings.Contains(content, "[Resolve]") ||
		!strings.Contains(content, "1.1.1.1#cloudflare-dns.com") ||
		!strings.Contains(content, "DNSOverTLS=yes") {
		t.Fatalf("drop-in içeriği eksik: %s", content)
	}

	tmp := filepath.Join(t.TempDir(), "99-engel-asici.conf")
	if IsDropInPresent(tmp) {
		t.Fatal("olmayan dosya present dönmemeli")
	}
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if !IsDropInPresent(tmp) {
		t.Fatal("oluşturulan dosya present dönmeli")
	}
}
