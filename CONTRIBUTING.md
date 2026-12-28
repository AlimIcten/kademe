# Contributing to Kademe / Katkıda Bulunma

Thank you for your interest in contributing to Kademe!

## Development Setup

- Go 1.26+
- Node.js 22+
- Wails v2 CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- On Linux: `gtk3`, `webkit2gtk-4.1`, and `libayatana-appindicator3` dev headers.

## Before Opening a Pull Request

1. Create a focused branch from `main` (e.g. `feat/...`, `fix/...`, `docs/...`).
2. Run checks locally:
   ```bash
   go vet ./internal/...
   go test -race -v ./internal/...
   CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
   cd frontend && npm ci && npm run build
   ```
3. Never commit binaries, archives (`.exe`, `.zip`, `.msi`), secrets, or local configuration files.
4. Keep UI copy concise and stick to the matte color palette (no bright/neon glows).
5. Ensure any changes to network/archive handling preserve DNS backup safety, `nftables` `bypass`, and `os.OpenRoot` extraction bounds.
