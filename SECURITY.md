# Security Policy / Güvenlik Politikası

## Supported Versions / Desteklenen Sürümler

| Version | Supported |
| ------- | --------- |
| 0.1.x   | Yes       |

## Reporting a Vulnerability / Güvenlik Açığı Bildirimi

Please do **not** open a public GitHub issue for security vulnerabilities.

Instead, report vulnerabilities privately via **GitHub Private Vulnerability Reporting**:

- https://github.com/AlimIcten/kademe/security/advisories/new

Lütfen güvenlik açıklarını herkese açık issue olarak bildirmeyin; yukarıdaki **GitHub Private Vulnerability Reporting** bağlantısını kullanarak özel olarak iletin.

### Response Timeline / Yanıt Süresi

- Initial acknowledgement within **5 business days**.
- Confirmed vulnerabilities are prioritized for a patched release and documented via GitHub Security Advisories.

### Out of Scope / Kapsam Dışı

Vulnerabilities inside third-party upstream binaries or services (such as `bol-van/zapret`, `WinDivert`, `Cloudflare WARP`, or `Quad9`) should be reported directly to their respective maintainers.

Kademe does not bundle obfuscators or packers and enforces:
- Zip-Slip path traversal protection and total extraction size/entry-count limits when unpacking Windows Zapret bundles.
- Isolated `nftables` `bypass` rules on Linux so traffic never blackholes if `nfqws` stops unexpectedly.
- Atomic config/backup writes with clean restoration of original DNS settings.
