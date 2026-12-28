# Engel Aşıcı

Linux ve Windows için tek tıkla çalışan, sade ve mat arayüzlü **3 aşamalı** ağ erişim aracı.

## Çalışma Mantığı

**Bağlan** düğmesine basıldığında sırasıyla aşağıdaki aşamaları dener ve erişim sağlanan ilk aşamada durur. İsterseniz alt kısımdan herhangi bir aşamayı elle de seçebilirsiniz.

1. **Şifreli DNS (En hızlı, ek yük yok)**
   - **Linux:** `systemd-resolved` drop-in dosyası (`/etc/systemd/resolved.conf.d/99-engel-asici.conf`) ile Cloudflare DNS-over-TLS (`1.1.1.1`). Mevcut `/etc/systemd/resolved.conf` dosyanız değiştirilmez. `systemd-resolved` yoksa gömülü yerel DoH vekili (`127.0.0.1:53`) devreye girer.
   - **Windows 11:** Yerleşik DNS-over-HTTPS (DoH) ile Cloudflare `1.1.1.1` / `1.0.0.1`.
   - **Windows 10:** Gömülü yerel DoH vekili (`127.0.0.1:53`).
2. **Şifreli DNS + DPI Aşma (Zapret)**
   - **Linux:** `nfqws` + izole `nftables` tablosu (`inet engel_asici_dpi`, `bypass` bayraklı — süreç kapansa bile internet kesilmez).
   - **Windows:** Resmi `bol-van/zapret-win-bundle` (`winws.exe` + `WinDivert.dll` + `WinDivert64.sys`) ile Türkiye ISS profilleri (`Türkiye Genel`, `Türk Telekom`, `Superonline`, `Alternatif / Kablonet`).
3. **Cloudflare WARP (Son çare tünel)**
   - Açılmadan önce Aşama 2 (`Zapret`) otomatik olarak durdurulur.
   - Resmi `warp-cli` üzerinden **MASQUE** protokolünü öncelikli kullanır.

## Derleme (Build)

Gereksinimler: Go 1.24+, Node.js 20+, Wails v2 CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`). Linux derlemesi için `gtk3`, `webkit2gtk-4.1` ve `libayatana-appindicator3` geliştirme paketleri gerekir.

```bash
# Linux derlemesi
./build/scripts/build-linux.sh

# Windows x64 çapraz derlemesi (Linux üzerinden, MinGW gerekmez)
./build/scripts/build-windows.sh

# İsteğe bağlı: Windows .exe yanına resmi zapret-win-bundle ekle
./build/scripts/fetch-zapret-win.sh
```

## Testler

```bash
go test -race -v ./...
cd frontend && npm run build
```

## Windows Defender / SmartScreen Notu

- `WinDivert64.sys` ağ paketlerini işleyen düşük seviyeli bir sürücü olduğu için Windows Defender veya bazı antivirüsler uyarı verebilir. Uygulama herhangi bir gizleyici/paketleyici (UPX vb.) kullanmaz ve resmi `bol-van/zapret-win-bundle` arşivini indirir.
- Windows'ta DNS değişikliği ve `WinDivert` için **Yönetici izni** gerekir.

---

## English Summary

**Engel Aşıcı** is a lightweight cross-platform (Linux & Windows) desktop app built with Go and Wails v2 that provides a matte, minimal UI over a 3-stage access fallback chain:

1. **Encrypted DNS:** Cloudflare DoT (`systemd-resolved` drop-in on Linux) / native DoH on Windows 11 / embedded local DoH forwarder fallback on Windows 10 and non-systemd Linux.
2. **Encrypted DNS + Zapret DPI:** `nfqws` with an isolated `nftables` `bypass` queue on Linux; `winws.exe` + `WinDivert` with Turkey ISP presets on Windows.
3. **Cloudflare WARP:** Official `warp-cli` preferring `MASQUE`, with strict mutual exclusion (Stage 2 is always stopped before Stage 3 starts).
