package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AlimIcten/kademe/internal/model"
)

func TestStoreDefaultsOnMissingFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ayarlar_ş_ı")
	s := NewStore(dir)

	cfg, warn := s.LoadSettings()
	if warn != "" {
		t.Fatalf("beklenmeyen uyarı: %s", warn)
	}
	if cfg.PreferredPresetID != "tr-genel" {
		t.Fatalf("beklenen varsayılan preset tr-genel, gelen: %s", cfg.PreferredPresetID)
	}
	if cfg.Theme != "dark" {
		t.Fatalf("beklenen varsayılan tema dark, gelen: %s", cfg.Theme)
	}
	if !cfg.MinimizeToTray {
		t.Fatal("MinimizeToTray varsayılan olarak true olmalı")
	}
	if len(cfg.ProbeTargets) == 0 {
		t.Fatal("ProbeTargets boş olmamalı")
	}
}

func TestStoreRoundTripAndUnicodePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "engel_aşıcı_türkçe")
	s := NewStore(dir)

	want := model.Settings{
		PreferredPresetID: "tr-superonline",
		AutoStart:         true,
		MinimizeToTray:    false,
		Theme:             "light",
		ProbeTargets:      []string{"discord.com:443"},
		CustomZapretDir:   filepath.Join(dir, "özel zapret"),
	}
	if err := s.SaveSettings(want); err != nil {
		t.Fatalf("SaveSettings hatası: %v", err)
	}

	got, warn := s.LoadSettings()
	if warn != "" {
		t.Fatalf("beklenmeyen uyarı: %s", warn)
	}
	if got.PreferredPresetID != want.PreferredPresetID ||
		got.AutoStart != want.AutoStart ||
		got.MinimizeToTray != want.MinimizeToTray ||
		got.Theme != want.Theme ||
		got.CustomZapretDir != want.CustomZapretDir {
		t.Fatalf("roundtrip uyuşmazlığı: got=%+v want=%+v", got, want)
	}

	// Ensure no leftover .tmp file.
	if _, err := os.Stat(s.ConfigPath() + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("geçici .tmp dosyası silinmemiş")
	}
}

func TestStoreRecoversFromCorruptedJSON(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	if err := os.WriteFile(s.ConfigPath(), []byte("{bozuk json"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, warn := s.LoadSettings()
	if warn == "" {
		t.Fatal("bozuk JSON için uyarı bekleniyordu")
	}
	if cfg.PreferredPresetID != "tr-genel" || cfg.Theme != "dark" {
		t.Fatalf("varsayılanlara dönülemedi: %+v", cfg)
	}
}

func TestStoreNormalizesInvalidThemeAndEmptyTargets(t *testing.T) {
	s := NewStore(t.TempDir())
	err := s.SaveSettings(model.Settings{
		Theme:        "neon-pink",
		ProbeTargets: []string{"", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.LoadSettings()
	if got.Theme != "dark" {
		t.Fatalf("geçersiz tema dark olmalıydı, gelen: %s", got.Theme)
	}
	if len(got.ProbeTargets) == 0 {
		t.Fatal("boş hedefler varsayılana dönmeliydi")
	}
}

func TestDNSBackupLifecycle(t *testing.T) {
	s := NewStore(t.TempDir())
	if s.HasDNSBackup() {
		t.Fatal("başta yedek olmamalı")
	}

	type sample struct {
		Mode string `json:"mode"`
	}
	if err := s.SaveDNSBackup(sample{Mode: "native-doh"}); err != nil {
		t.Fatal(err)
	}
	if !s.HasDNSBackup() {
		t.Fatal("yedek oluşturulduktan sonra HasDNSBackup true olmalı")
	}
	var got sample
	if err := s.LoadDNSBackup(&got); err != nil {
		t.Fatal(err)
	}
	if got.Mode != "native-doh" {
		t.Fatalf("beklenen native-doh, gelen: %s", got.Mode)
	}
	if err := s.ClearDNSBackup(); err != nil {
		t.Fatal(err)
	}
	if s.HasDNSBackup() {
		t.Fatal("silindikten sonra HasDNSBackup false olmalı")
	}
	// Clearing twice must remain idempotent.
	if err := s.ClearDNSBackup(); err != nil {
		t.Fatalf("ikinci ClearDNSBackup hata vermemeli: %v", err)
	}
}
