package dpi

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// WindowsBundleURL points to the official bol-van/zapret-win-bundle master archive.
	WindowsBundleURL     = "https://github.com/bol-van/zapret-win-bundle/archive/refs/heads/master.zip"
	maxExtractBytes      = 128 << 20 // 128 MiB safety cap per extracted file
	maxTotalExtractBytes = 256 << 20 // 256 MiB safety cap across the entire archive
	maxExtractEntries    = 500       // safety cap on total zip entries inspected
)

// FindLinuxBinary locates nfqws across custom, bundled, system, and user directories.
func FindLinuxBinary(customDir, dataDir string) (string, string) {
	candidates := []string{}
	if customDir != "" {
		candidates = append(candidates,
			filepath.Join(customDir, "nfqws"),
			filepath.Join(customDir, "binaries", "my", "nfqws"),
			filepath.Join(customDir, "nfq", "nfqws"),
		)
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "zapret", "nfqws"),
			filepath.Join(exeDir, "nfqws"),
		)
	}
	if dataDir != "" {
		candidates = append(candidates, filepath.Join(dataDir, "zapret", "nfqws"))
	}
	candidates = append(candidates,
		"/usr/local/bin/nfqws",
		"/opt/zapret/nfq/nfqws",
		"/opt/zapret/binaries/my/nfqws",
	)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates,
			filepath.Join(home, "zapret", "binaries", "my", "nfqws"),
			filepath.Join(home, "zapret", "nfq", "nfqws"),
		)
	}

	for _, p := range candidates {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			if info, statErr := os.Stat(resolved); statErr == nil && !info.IsDir() {
				baseDir := filepath.Dir(p)
				// For ~/zapret/binaries/my/nfqws or /opt/zapret/nfq/nfqws, climb to repo root if files/fake exists.
				for _, up := range []string{
					filepath.Clean(filepath.Join(baseDir, "..", "..")),
					filepath.Clean(filepath.Join(baseDir, "..")),
					baseDir,
				} {
					if _, err := os.Stat(filepath.Join(up, "files", "fake")); err == nil {
						return resolved, up
					}
				}
				return resolved, baseDir
			}
		}
	}
	return "", ""
}

// FindWindowsBinary locates winws.exe together with WinDivert.dll and WinDivert64.sys.
func FindWindowsBinary(customDir, dataDir string) (string, string) {
	dirs := []string{}
	if customDir != "" {
		dirs = append(dirs, customDir, filepath.Join(customDir, "zapret-winws"))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		dirs = append(dirs,
			filepath.Join(exeDir, "zapret"),
			filepath.Join(exeDir, "zapret-winws"),
		)
	}
	if dataDir != "" {
		dirs = append(dirs, filepath.Join(dataDir, "zapret"))
	}

	for _, d := range dirs {
		exePath := filepath.Join(d, "winws.exe")
		dllPath := filepath.Join(d, "WinDivert.dll")
		sysPath := filepath.Join(d, "WinDivert64.sys")
		if fileExists(exePath) && fileExists(dllPath) && fileExists(sysPath) {
			return exePath, d
		}
	}
	return "", ""
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// VerifyFileSHA256 checks that a file's SHA-256 digest matches expectedHex (case-insensitive).
func VerifyFileSHA256(path, expectedHex string) error {
	expected := strings.ToLower(strings.TrimSpace(expectedHex))
	if expected == "" {
		return errors.New("beklenen SHA-256 özeti boş")
	}
	if len(expected) != 64 {
		return errors.New("geçersiz SHA-256 özeti uzunluğu")
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != expected {
		return fmt.Errorf("SHA-256 uyuşmazlığı: beklenen %s, bulunan %s", expected, got)
	}
	return nil
}

// SafeExtractZip extracts entries from zipPath into destDir while blocking Zip-Slip
// path traversal, absolute paths, and symbolic links.
// If subPrefix is non-empty, only entries under that normalized prefix are extracted
// with subPrefix stripped.
func SafeExtractZip(zipPath, destDir, subPrefix string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("arşiv açılamadı: %w", err)
	}
	defer func() { _ = zr.Close() }()

	cleanDest, err := filepath.Abs(filepath.Clean(destDir))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cleanDest, 0o755); err != nil {
		return err
	}

	normPrefix := strings.TrimPrefix(strings.ReplaceAll(subPrefix, "\\", "/"), "/")
	if normPrefix != "" && !strings.HasSuffix(normPrefix, "/") {
		normPrefix += "/"
	}

	extracted := 0
	var entriesSeen int
	var totalWritten int64
	for _, f := range zr.File {
		entriesSeen++
		if entriesSeen > maxExtractEntries {
			return fmt.Errorf("arşiv dosya sayısı sınırını (%d) aşıyor", maxExtractEntries)
		}

		// Reject symlinks unconditionally.
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("güvenlik nedeniyle sembolik bağ reddedildi: %s", f.Name)
		}

		entryName := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasPrefix(entryName, "/") || strings.Contains(entryName, "\x00") {
			return fmt.Errorf("geçersiz arşiv yolu: %s", f.Name)
		}

		// Detect raw path traversal segments before any prefix stripping.
		for _, seg := range strings.Split(entryName, "/") {
			if seg == ".." {
				return fmt.Errorf("güvenlik nedeniyle yol dışına çıkış reddedildi: %s", f.Name)
			}
		}

		rel := entryName
		if normPrefix != "" {
			idx := strings.Index(entryName, normPrefix)
			if idx < 0 {
				continue
			}
			rel = entryName[idx+len(normPrefix):]
			if rel == "" {
				continue
			}
		}

		targetPath := filepath.Join(cleanDest, filepath.FromSlash(rel))
		absTarget, err := filepath.Abs(filepath.Clean(targetPath))
		if err != nil {
			return err
		}
		if absTarget != cleanDest && !strings.HasPrefix(absTarget, cleanDest+string(os.PathSeparator)) {
			return fmt.Errorf("güvenlik nedeniyle hedef dizin dışı yol reddedildi: %s", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(absTarget, 0o755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(absTarget), 0o755); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(absTarget, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return err
		}
		written, copyErr := io.Copy(out, io.LimitReader(rc, maxExtractBytes+1))
		_ = rc.Close()
		closeErr := out.Close()
		if copyErr != nil {
			_ = os.Remove(absTarget)
			return copyErr
		}
		if closeErr != nil {
			_ = os.Remove(absTarget)
			return closeErr
		}
		if written > maxExtractBytes {
			_ = os.Remove(absTarget)
			return fmt.Errorf("dosya boyut sınırını aşıyor: %s", f.Name)
		}
		totalWritten += written
		if totalWritten > maxTotalExtractBytes {
			_ = os.Remove(absTarget)
			return fmt.Errorf("toplam arşiv boyut sınırını (%d MiB) aşıyor", maxTotalExtractBytes>>20)
		}
		extracted++
	}

	if extracted == 0 {
		return errors.New("arşiv içinde uygun Zapret dosyaları bulunamadı")
	}
	return nil
}

// DownloadWindowsBundle downloads official bol-van/zapret-win-bundle and extracts
// zapret-winws/ binaries into destDir.
func DownloadWindowsBundle(ctx context.Context, destDir string) error {
	client := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, WindowsBundleURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "EngelAsici/0.1")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Zapret paketi indirilemedi: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Zapret indirme hatası (HTTP %d)", resp.StatusCode)
	}

	tmpZip, err := os.CreateTemp("", "zapret-win-bundle-*.zip")
	if err != nil {
		return err
	}
	tmpPath := tmpZip.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if _, err := io.Copy(tmpZip, io.LimitReader(resp.Body, 100<<20)); err != nil {
		_ = tmpZip.Close()
		return fmt.Errorf("indirme yarıda kesildi: %w", err)
	}
	if err := tmpZip.Close(); err != nil {
		return err
	}

	if err := SafeExtractZip(tmpPath, destDir, "zapret-winws"); err != nil {
		return err
	}

	// Verify required core files exist after extraction.
	for _, reqFile := range []string{"winws.exe", "WinDivert.dll", "WinDivert64.sys"} {
		if !fileExists(filepath.Join(destDir, reqFile)) {
			return fmt.Errorf("eksik dosya: %s", reqFile)
		}
	}
	return nil
}
