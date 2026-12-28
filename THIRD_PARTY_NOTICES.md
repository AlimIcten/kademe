# Third-Party Notices / Üçüncü Taraf Bileşenler ve Atıflar

Kademe itself is licensed under the **MIT License** (see [`LICENSE`](./LICENSE)).
It builds upon the following open-source libraries, external tools, and public DNS/network services.

## Direct Dependencies (Doğrudan Bağımlılıklar)

| Component | Purpose | License | Upstream |
| --- | --- | --- | --- |
| **Wails v2** | Cross-platform desktop framework (Go + native WebView) | MIT | https://github.com/wailsapp/wails |
| **fyne.io/systray** | Native system tray integration (Linux & Windows) | Apache-2.0 | https://github.com/fyne-io/systray |
| **golang.org/x/sys** | OS-level system/registry/token APIs (Windows & Linux) | BSD-3-Clause | https://github.com/golang/sys |
| **Vite** | Frontend bundler | MIT | https://github.com/vitejs/vite |
| **TypeScript** | Typed frontend language | Apache-2.0 | https://github.com/microsoft/TypeScript |

## External Tools & Bundled Release Components (Harici Araçlar)

| Component | Purpose | License | Upstream |
| --- | --- | --- | --- |
| **Zapret** & **zapret-win-bundle** (`nfqws`, `winws.exe`) | Stage 2 DPI circumvention engine | MIT | https://github.com/bol-van/zapret · https://github.com/bol-van/zapret-win-bundle |
| **WinDivert** (`WinDivert.dll`, `WinDivert64.sys`) | Windows packet interception driver used by `winws.exe` | LGPL-3.0 / GPL-2.0 (dual) | https://github.com/basil00/WinDivert |
| **Cloudflare 1.1.1.1 & WARP** (`warp-cli`) | Stage 1 DoH/DoT resolver and optional Stage 3 MASQUE tunnel | Cloudflare Terms | https://one.one.one.one |
| **Quad9** (`9.9.9.9`) | Fallback DoH endpoint for the embedded local proxy | Quad9 Service Terms | https://www.quad9.net |

> **Note on Windows Release Bundles:**
> The optional `kademe-windows-amd64-with-zapret.zip` archive includes unmodified binaries extracted from the official `bol-van/zapret-win-bundle` release for convenience. **WinDivert** is a separate component dual-licensed under **LGPL-3.0 / GPL-2.0**; its source code is available at the upstream link above.
> **Cloudflare WARP** is *not* bundled — if Stage 3 is needed on Windows, Kademe invokes `winget` or Cloudflare's official MSI installer.
