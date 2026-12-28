# Kademe

[![CI](https://github.com/AlimIcten/kademe/actions/workflows/ci.yml/badge.svg)](https://github.com/AlimIcten/kademe/actions/workflows/ci.yml)
[![CodeQL](https://github.com/AlimIcten/kademe/actions/workflows/codeql.yml/badge.svg)](https://github.com/AlimIcten/kademe/actions/workflows/codeql.yml)
[![Release](https://img.shields.io/github/v/release/AlimIcten/kademe)](https://github.com/AlimIcten/kademe/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-5C7A6B.svg)](./LICENSE)
![Go Version](https://img.shields.io/badge/Go-1.26+-55697A.svg)
![Platforms](https://img.shields.io/badge/Platform-Linux%20%7C%20Windows-55697A.svg)

**Linux ve Windows için sade, mat arayüzlü 3 aşamalı ağ erişim aracı.**  
*A minimal, matte cross-platform desktop app that escalates through Encrypted DNS → Zapret DPI → Cloudflare WARP automatically.*

[Türkçe](#türkçe) · [English](#english) · [Üçüncü Taraf Atıfları / Credits](./THIRD_PARTY_NOTICES.md)

---

## Türkçe

### Nasıl Çalışır?

**Bağlan** düğmesine basıldığında Kademe en hafif yöntemden başlayarak üç aşamayı sırayla dener ve hedef adreslere (varsayılan: `discord.com:443`, `www.roblox.com:443`) gerçek TLS bağlantısı kurulabilen **ilk aşamada** durur. İsterseniz alt kısımdaki kartlardan herhangi bir aşamayı elle de seçebilirsiniz.

```text
[Bağlan]
   │
   ├─► 1. Şifreli DNS (DoT / DoH)       ──► Erişim var mı? ──► EVET: Burada kal (en düşük gecikme)
   │                                            │ HAYIR
   ├─► 2. Şifreli DNS + DPI (Zapret)    ──► Erişim var mı? ──► EVET: Burada kal (VPN'siz)
   │                                            │ HAYIR
   └─► 3. Cloudflare WARP (MASQUE)      ──► Aşama 2 durdurulur, WARP açılır
```

### Özellikler

- **Hibrit Mod:** Tek tıkla otomatik 1 → 2 → 3 geçişi veya tekil aşama seçimi.
- **Aşama 1 — Şifreli DNS:**
  - *Linux:* Mevcut `/etc/systemd/resolved.conf` dosyanıza dokunmadan `/etc/systemd/resolved.conf.d/99-kademe.conf` drop-in dosyası ile Cloudflare DNS-over-TLS. `systemd-resolved` aktif değilse gömülü yerel DoH vekili (`127.0.0.1:53`, Cloudflare + Quad9 yedek).
  - *Windows 11:* Yerleşik DNS-over-HTTPS (DoH) (`1.1.1.1` / `1.0.0.1`).
  - *Windows 10:* Gömülü yerel DoH vekili (`127.0.0.1:53`).
- **Aşama 2 — DPI Aşma (Zapret):**
  - *Linux:* `nfqws` + izole `nftables` tablosu (`inet kademe_dpi`, `queue num 200 bypass` — süreç kapansa bile internet kesilmez).
  - *Windows:* Resmi `bol-van/zapret-win-bundle` (`winws.exe` + `WinDivert64.sys`), Zip-Slip / zip-bomb korumalı arşiv çıkarıcı ve Türkiye ISS profilleri (`Türkiye Genel`, `Türk Telekom`, `Superonline`, `Alternatif / Kablonet`).
- **Aşama 3 — Cloudflare WARP:**
  - Resmi `warp-cli` üzerinden **MASQUE** protokolü öncelikli bağlantı.
  - Çakışmayı önlemek için WARP açılmadan önce Aşama 2 (`Zapret`) kesin olarak durdurulur.
- **Güvenli Yedekleme ve Sıfırlama:** İlk DNS değişikliğinden önce orijinal ayarlar yedeklenir; **Ayarları Sıfırla** (iki adımlı onaylı) tüm katmanları kısmi hatalara rağmen temizlemeye çalışır.
- **Mat Arayüz:** Parlak/neon renk ve parlama efekti içermeyen koyu ve açık mat tema, sistem tepsisi desteği, isteğe bağlı başlangıçta açma ve açılır/kapanır günlük paneli.

### Kurulum (Hazır Sürümler)

[Releases](https://github.com/AlimIcten/kademe/releases/latest) sayfasından sisteminize uygun dosyayı indirebilirsiniz:

| Dosya | Platform | Açıklama |
| --- | --- | --- |
| `kademe-windows-amd64-with-zapret.zip` | Windows x64 | **Önerilen (kurulumsuz):** `kademe.exe` + resmi `zapret/` paketi hazır halde gelir. Klasöre çıkarıp `kademe.exe`'yi çalıştırın. |
| `kademe-windows-amd64.exe` | Windows x64 | Yalnızca uygulama dosyası. Aşama 2 gerekirse uygulama içinden **Zapret İndir** ile çekebilirsiniz. |
| `kademe-linux-amd64` | Linux x64 | Çalıştırılabilir dosya (`chmod +x kademe-linux-amd64 && ./kademe-linux-amd64`). GTK3 ve WebKitGTK 4.1 gerektirir. |
| `SHA256SUMS.txt` | Tümü | İndirdiğiniz dosyaların bütünlük özetleri. |

> **Windows Defender / SmartScreen Notu:** `WinDivert64.sys` ağ paketlerini işleyen düşük seviyeli bir sürücü olduğu için Windows Defender veya bazı antivirüsler uyarı verebilir. Kademe herhangi bir paketleyici/gizleyici (UPX vb.) kullanmaz ve Windows paketinde doğrudan resmi `bol-van/zapret-win-bundle` dosyaları yer alır. DNS değişikliği ve `WinDivert` için Windows'ta **Yönetici izni** gerekir.

### Kullanılan Araçlar, Kütüphaneler ve Atıflar

| Bileşen | Rolü | Lisans | Bağlantı |
| --- | --- | --- | --- |
| **Wails v2** | Çapraz platform masaüstü çatısı (Go + WebView) | MIT | [wailsapp/wails](https://github.com/wailsapp/wails) |
| **fyne.io/systray** | Sistem tepsisi entegrasyonu | Apache-2.0 | [fyne-io/systray](https://github.com/fyne-io/systray) |
| **golang.org/x/sys** | İşletim sistemi, kayıt defteri ve yetki API'leri | BSD-3-Clause | [golang/sys](https://github.com/golang/sys) |
| **Vite / TypeScript** | Ön yüz derleme ve tip güvenliği | MIT / Apache-2.0 | [vitejs/vite](https://github.com/vitejs/vite) |
| **Zapret / zapret-win-bundle** | Aşama 2 DPI aşma motoru (`nfqws` / `winws.exe`) | MIT | [bol-van/zapret](https://github.com/bol-van/zapret) · [zapret-win-bundle](https://github.com/bol-van/zapret-win-bundle) |
| **WinDivert** | `winws.exe` tarafından kullanılan Windows sürücüsü | LGPL-3.0 / GPL-2.0 | [basil00/WinDivert](https://github.com/basil00/WinDivert) |
| **Cloudflare 1.1.1.1 & WARP** | Şifreli DNS ve Aşama 3 tünel (`warp-cli`) | Cloudflare Terms | [one.one.one.one](https://one.one.one.one) |
| **Quad9** | Gömülü yerel DoH vekili yedek sunucusu | Quad9 Terms | [quad9.net](https://www.quad9.net) |

Ayrıntılar için [`THIRD_PARTY_NOTICES.md`](./THIRD_PARTY_NOTICES.md) dosyasına bakın.

### Kaynaktan Derleme ve Testler

Gereksinimler: Go 1.26+, Node.js 22+, Wails v2 CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`). Linux derlemesi için `gtk3`, `webkit2gtk-4.1` ve `libayatana-appindicator3` geliştirme paketleri gerekir.

```bash
# Testler ve ön yüz kontrolü
go test -race -v ./internal/...
cd frontend && npm ci && npm run build && cd ..

# Linux derlemesi
./build/scripts/build-linux.sh

# Windows x64 çapraz derlemesi (Linux üzerinden, MinGW gerekmez)
./build/scripts/build-windows.sh

# İsteğe bağlı: Windows .exe yanına resmi zapret-win-bundle ekle
./build/scripts/fetch-zapret-win.sh
```

### Proje Yapısı

```text
.
├── app.go                 # Wails köprüsü ve uygulama yaşam döngüsü
├── main.go                # Pencere ayarları ve temiz kapanış
├── frontend/              # Vite + TypeScript + mat CSS arayüz
├── internal/
│   ├── autostart/         # XDG .desktop (Linux) / HKCU Run (Windows)
│   ├── config/            # Atomik ayar ve DNS yedek deposu
│   ├── dns/               # Aşama 1: systemd-resolved drop-in / Win11 DoH / yerel DoH
│   ├── doh/               # Gömülü yerel UDP → DoH vekili (Cloudflare + Quad9)
│   ├── dpi/               # Aşama 2: Zapret profilleri, os.OpenRoot ZIP çıkarıcı, nfqws/winws
│   ├── engine/            # Durum makinesi (karşılıklı dışlama, iptal, sıfırlama)
│   ├── model/             # Ortak veri tipleri
│   ├── platform/          # Yönetici yetkisi kontrolü ve UAC yükseltme
│   ├── probe/             # Gerçek DNS + sinkhole filtresi + TLS el sıkışma testi
│   ├── tray/              # Sistem tepsisi denetleyicisi ve simgeler
│   └── warp/              # Aşama 3: warp-cli (MASQUE öncelikli)
└── build/scripts/         # Linux / Windows derleme ve paketleme betikleri
```

---

## English

### Overview

**Kademe** is a lightweight desktop utility for Linux and Windows built with Go and Wails v2. Clicking **Connect** tests three escalating access stages and stops at the first stage where real TLS handshakes succeed against the configured targets (default: `discord.com:443`, `www.roblox.com:443`):

1. **Encrypted DNS:** Cloudflare DoT via an isolated drop-in (`/etc/systemd/resolved.conf.d/99-kademe.conf`) on Linux, native DoH on Windows 11, or an embedded local DoH proxy (`127.0.0.1:53`, Cloudflare primary + Quad9 fallback) on Windows 10 and non-systemd Linux.
2. **Encrypted DNS + Zapret DPI:** `nfqws` with an isolated `nftables` `bypass` queue (`inet kademe_dpi`) on Linux; `winws.exe` + `WinDivert` with Turkish ISP presets on Windows. Archive extraction uses Go's `os.OpenRoot`, `filepath.IsLocal`, and entry/size caps against Zip-Slip and zip bombs.
3. **Cloudflare WARP:** Official `warp-cli` preferring `MASQUE`. Stage 2 is strictly stopped before Stage 3 starts.

### Downloads & Build

Grab the pre-built assets (`kademe-windows-amd64-with-zapret.zip`, `kademe-windows-amd64.exe`, `kademe-linux-amd64`, and `SHA256SUMS.txt`) from the [Releases](https://github.com/AlimIcten/kademe/releases/latest) page, or build from source using the commands above.

### Windows Defender / SmartScreen Note

`WinDivert64.sys` is a legitimate low-level packet-interception driver that antivirus tools occasionally flag. Kademe uses no obfuscators or packers, and the optional Windows ZIP bundles unmodified binaries from `bol-van/zapret-win-bundle`. Administrator privileges are required on Windows for DNS changes and `WinDivert`.

### Security, Contributing & License

- **Security:** Please report vulnerabilities privately via [`SECURITY.md`](./SECURITY.md) / GitHub Private Vulnerability Reporting.
- **Contributing:** See [`CONTRIBUTING.md`](./CONTRIBUTING.md) and [`CODE_OF_CONDUCT.md`](./CODE_OF_CONDUCT.md).
- **Third-party notices:** See [`THIRD_PARTY_NOTICES.md`](./THIRD_PARTY_NOTICES.md).
- **License:** [MIT License](./LICENSE) — Copyright (c) 2026 Alim İçten.
