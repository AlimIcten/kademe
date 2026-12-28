package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/AlimIcten/kademe/internal/model"
)

const (
	appDirName     = "kademe"
	configFileName = "config.json"
	backupFileName = "dns_backup.json"
)

// DefaultSettings returns clean initial settings for first launch.
func DefaultSettings() model.Settings {
	return model.Settings{
		PreferredPresetID: "tr-genel",
		AutoStart:         false,
		MinimizeToTray:    true,
		Theme:             "dark",
		ProbeTargets:      []string{"discord.com:443", "www.roblox.com:443"},
	}
}

// Store persists user settings and DNS backups atomically inside baseDir.
type Store struct {
	mu      sync.Mutex
	baseDir string
}

// DefaultDir returns the OS-specific configuration directory for Kademe.
func DefaultDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("kullanıcı ayar klasörü bulunamadı: %w", err)
	}
	return filepath.Join(dir, appDirName), nil
}

// NewStore creates a Store backed by baseDir.
func NewStore(baseDir string) *Store {
	return &Store{baseDir: baseDir}
}

// BaseDir returns the configured storage directory.
func (s *Store) BaseDir() string {
	return s.baseDir
}

// ConfigPath returns the full path to config.json.
func (s *Store) ConfigPath() string {
	return filepath.Join(s.baseDir, configFileName)
}

// DNSBackupPath returns the full path to dns_backup.json.
func (s *Store) DNSBackupPath() string {
	return filepath.Join(s.baseDir, backupFileName)
}

// LoadSettings reads settings from disk. Missing or corrupted files return defaults
// so the app can always start cleanly. A non-nil warning string is returned when
// recovery from corrupted JSON occurs.
func (s *Store) LoadSettings() (model.Settings, string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	defaults := DefaultSettings()
	data, err := os.ReadFile(s.ConfigPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return defaults, ""
		}
		return defaults, fmt.Sprintf("Ayar dosyası okunamadı, varsayılanlar yüklendi: %v", err)
	}

	var cfg model.Settings
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaults, "Ayar dosyası bozulmuş, varsayılanlar yüklendi."
	}

	normalizeSettings(&cfg)
	return cfg, ""
}

// SaveSettings validates and atomically writes settings to disk.
func (s *Store) SaveSettings(cfg model.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	normalizeSettings(&cfg)
	return s.writeAtomicJSON(s.ConfigPath(), cfg)
}

// HasDNSBackup reports whether a DNS backup file currently exists.
func (s *Store) HasDNSBackup() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := os.Stat(s.DNSBackupPath())
	return err == nil
}

// SaveDNSBackup atomically stores arbitrary backup JSON data.
func (s *Store) SaveDNSBackup(payload any) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.writeAtomicJSON(s.DNSBackupPath(), payload)
}

// LoadDNSBackup unmarshals dns_backup.json into dst. Returns os.ErrNotExist if absent.
func (s *Store) LoadDNSBackup(dst any) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.DNSBackupPath())
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("DNS yedek dosyası okunamadı: %w", err)
	}
	return nil
}

// ClearDNSBackup deletes dns_backup.json if present.
func (s *Store) ClearDNSBackup() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	err := os.Remove(s.DNSBackupPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func normalizeSettings(cfg *model.Settings) {
	if cfg.PreferredPresetID == "" {
		cfg.PreferredPresetID = "tr-genel"
	}
	if cfg.Theme != "dark" && cfg.Theme != "light" {
		cfg.Theme = "dark"
	}
	cleaned := make([]string, 0, len(cfg.ProbeTargets))
	for _, t := range cfg.ProbeTargets {
		if t != "" {
			cleaned = append(cleaned, t)
		}
	}
	if len(cleaned) == 0 {
		cleaned = []string{"discord.com:443", "www.roblox.com:443"}
	}
	cfg.ProbeTargets = cleaned
}

func (s *Store) writeAtomicJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("klasör oluşturulamadı: %w", err)
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("JSON oluşturulamadı: %w", err)
	}
	data = append(data, '\n')

	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("geçici dosya açılamadı: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("dosya yazılamadı: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("diske senkronizasyon başarısız: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("dosya kapatılamadı: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("dosya taşınamadı: %w", err)
	}
	return nil
}
