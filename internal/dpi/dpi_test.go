package dpi

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPresetsValidAndUnknownRejected(t *testing.T) {
	presets := AllPresets()
	if len(presets) < 3 {
		t.Fatalf("en az 3 profil bekleniyordu, gelen: %d", len(presets))
	}
	seen := map[string]bool{}
	for _, p := range presets {
		if p.ID == "" || p.Name == "" {
			t.Fatalf("eksik profil bilgisi: %+v", p)
		}
		if seen[p.ID] {
			t.Fatalf("tekrar eden profil ID: %s", p.ID)
		}
		seen[p.ID] = true

		got, err := GetPreset(p.ID)
		if err != nil || got.ID != p.ID {
			t.Fatalf("GetPreset(%s) başarısız: %v", p.ID, err)
		}
		linuxArgs := BuildLinuxArgs(p, "")
		if len(linuxArgs) < 3 {
			t.Fatalf("Linux args çok kısa: %+v", linuxArgs)
		}
		winArgs := BuildWindowsArgs(p, "")
		if len(winArgs) < 3 {
			t.Fatalf("Windows args çok kısa: %+v", winArgs)
		}
	}

	if _, err := GetPreset("olmayan-profil"); err == nil {
		t.Fatal("bilinmeyen profil hata döndürmeliydi")
	}
}

func TestVerifyFileSHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.bin")
	data := []byte("engel-asici-sha-test")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	hexSum := hex.EncodeToString(sum[:])

	if err := VerifyFileSHA256(path, strings.ToUpper(hexSum)); err != nil {
		t.Fatalf("büyük harfli doğru SHA-256 kabul edilmeliydi: %v", err)
	}
	if err := VerifyFileSHA256(path, ""); err == nil {
		t.Fatal("boş SHA-256 reddedilmeliydi")
	}
	if err := VerifyFileSHA256(path, "abc"); err == nil {
		t.Fatal("kısa SHA-256 reddedilmeliydi")
	}
	if err := VerifyFileSHA256(path, strings.Repeat("0", 64)); err == nil {
		t.Fatal("yanlış SHA-256 reddedilmeliydi")
	}
}

func createTestZip(t *testing.T, entries map[string]string) string {
	t.Helper()
	zipPath := filepath.Join(t.TempDir(), "test.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return zipPath
}

func TestSafeExtractZipRejectsZipSlip(t *testing.T) {
	evilZip := createTestZip(t, map[string]string{
		"zapret-win-bundle-master/zapret-winws/../../evil.txt": "pwn",
	})
	dest := filepath.Join(t.TempDir(), "out")
	if err := SafeExtractZip(evilZip, dest, "zapret-winws"); err == nil {
		t.Fatal("Zip-Slip yolu reddedilmeliydi")
	}

	absZip := createTestZip(t, map[string]string{
		"/etc/passwd": "nope",
	})
	if err := SafeExtractZip(absZip, dest, ""); err == nil {
		t.Fatal("mutlak yol arşiv girişi reddedilmeliydi")
	}
}

func TestSafeExtractZipExtractsPrefixCleanly(t *testing.T) {
	goodZip := createTestZip(t, map[string]string{
		"zapret-win-bundle-master/README.md":                     "ignore",
		"zapret-win-bundle-master/zapret-winws/winws.exe":        "bin",
		"zapret-win-bundle-master/zapret-winws/WinDivert.dll":    "dll",
		"zapret-win-bundle-master/zapret-winws/WinDivert64.sys":  "sys",
	})
	dest := filepath.Join(t.TempDir(), "dest")
	if err := SafeExtractZip(goodZip, dest, "zapret-winws"); err != nil {
		t.Fatalf("geçerli arşiv çıkarılamadı: %v", err)
	}
	for _, f := range []string{"winws.exe", "WinDivert.dll", "WinDivert64.sys"} {
		if !fileExists(filepath.Join(dest, f)) {
			t.Fatalf("%s çıkarılmış olmalıydı", f)
		}
	}
	if fileExists(filepath.Join(dest, "README.md")) {
		t.Fatal("prefix dışındaki README.md çıkarılmamalıydı")
	}
}

func TestSafeExtractZipRejectsTooManyEntries(t *testing.T) {
	entries := make(map[string]string, maxExtractEntries+5)
	for i := 0; i <= maxExtractEntries+1; i++ {
		entries[fmt.Sprintf("zapret-winws/f%04d.txt", i)] = "x"
	}
	bigZip := createTestZip(t, entries)
	dest := filepath.Join(t.TempDir(), "too-many")
	if err := SafeExtractZip(bigZip, dest, "zapret-winws"); err == nil {
		t.Fatal("dosya sayısı sınırını aşan arşiv reddedilmeliydi")
	}
}
