//go:build windows

package dns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/windows/registry"

	"github.com/AlimIcten/kademe/internal/config"
	"github.com/AlimIcten/kademe/internal/doh"
)

const win11MinBuild = 22000

type windowsManager struct {
	mu      sync.Mutex
	store   *config.Store
	proxy   *doh.Server
	applied bool
	mode    string
}

// NewManager returns the Windows Stage 1 DNS manager.
func NewManager(store *config.Store) Manager {
	return &windowsManager{
		store: store,
		proxy: doh.NewServer("127.0.0.1:53"),
		mode:  detectWindowsDNSMode(),
	}
}

func windowsBuildNumber() int {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer func() { _ = k.Close() }()
	val, _, err := k.GetStringValue("CurrentBuildNumber")
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(val))
	if err != nil {
		return 0
	}
	return n
}

func detectWindowsDNSMode() string {
	if windowsBuildNumber() >= win11MinBuild {
		return "Windows yerleşik DoH"
	}
	return "yerel DoH (127.0.0.1:53)"
}

func (m *windowsManager) Mode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mode == "" {
		m.mode = detectWindowsDNSMode()
	}
	return m.mode
}

func (m *windowsManager) HasBackup() bool {
	return m.store != nil && m.store.HasDNSBackup()
}

func (m *windowsManager) IsApplied(_ context.Context) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applied || (m.proxy != nil && m.proxy.IsRunning())
}

func (m *windowsManager) Apply(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	build := windowsBuildNumber()
	adapters, err := listActiveAdapters(ctx)
	if err != nil {
		return fmt.Errorf("aktif ağ bağdaştırıcıları okunamadı: %w", err)
	}
	if len(adapters) == 0 {
		return errors.New("aktif ağ bağdaştırıcısı bulunamadı")
	}

	// Never overwrite an existing backup while already applied.
	if m.store != nil && !m.store.HasDNSBackup() {
		mode := "local-doh"
		if build >= win11MinBuild {
			mode = "native-doh"
		}
		if err := m.store.SaveDNSBackup(WindowsBackup{
			Mode:     mode,
			Adapters: adapters,
		}); err != nil {
			return err
		}
	}

	if build >= win11MinBuild {
		m.mode = "Windows yerleşik DoH"
		if err := applyWin11DoH(ctx, adapters); err != nil {
			return err
		}
	} else {
		m.mode = "yerel DoH (127.0.0.1:53)"
		if err := m.proxy.Start(ctx); err != nil {
			return err
		}
		if err := setAdaptersDNS(ctx, adapters, []string{"127.0.0.1"}); err != nil {
			m.proxy.Stop()
			return err
		}
	}

	flushWindowsDNS(ctx)
	m.applied = true
	return nil
}

func (m *windowsManager) Restore(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.proxy != nil && m.proxy.IsRunning() {
		m.proxy.Stop()
	}

	var bkp WindowsBackup
	if m.store != nil && m.store.LoadDNSBackup(&bkp) == nil {
		for _, ad := range bkp.Adapters {
			if ad.Alias == "" {
				continue
			}
			escaped := escapePSString(ad.Alias)
			var ps string
			if ad.IsDHCP || len(ad.ServersIPv4) == 0 {
				ps = fmt.Sprintf("Set-DnsClientServerAddress -InterfaceAlias '%s' -ResetServerAddresses", escaped)
			} else {
				quoted := make([]string, 0, len(ad.ServersIPv4))
				for _, s := range ad.ServersIPv4 {
					quoted = append(quoted, "'"+escapePSString(s)+"'")
				}
				ps = fmt.Sprintf("Set-DnsClientServerAddress -InterfaceAlias '%s' -ServerAddresses @(%s)", escaped, strings.Join(quoted, ","))
			}
			if _, err := runHidden(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", ps); err != nil {
				return fmt.Errorf("%s DNS geri yüklenemedi: %w", ad.Alias, err)
			}
		}
		_ = m.store.ClearDNSBackup()
	}

	flushWindowsDNS(ctx)
	m.applied = false
	return nil
}

func applyWin11DoH(ctx context.Context, adapters []AdapterBackup) error {
	for _, ip := range []string{"1.1.1.1", "1.0.0.1"} {
		_, _ = runHidden(ctx, "netsh", "dns", "add", "encryption",
			"server="+ip,
			"dohtemplate=https://cloudflare-dns.com/dns-query",
			"autoupgrade=yes",
			"udpfallback=no",
		)
	}
	return setAdaptersDNS(ctx, adapters, []string{"1.1.1.1", "1.0.0.1"})
}

func setAdaptersDNS(ctx context.Context, adapters []AdapterBackup, servers []string) error {
	quoted := make([]string, 0, len(servers))
	for _, s := range servers {
		quoted = append(quoted, "'"+escapePSString(s)+"'")
	}
	serverExpr := "@(" + strings.Join(quoted, ",") + ")"

	for _, ad := range adapters {
		if ad.Alias == "" {
			continue
		}
		ps := fmt.Sprintf("Set-DnsClientServerAddress -InterfaceAlias '%s' -ServerAddresses %s",
			escapePSString(ad.Alias), serverExpr)
		if _, err := runHidden(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", ps); err != nil {
			return fmt.Errorf("%s için DNS ayarlanamadı: %w", ad.Alias, err)
		}
	}
	return nil
}

func listActiveAdapters(ctx context.Context) ([]AdapterBackup, error) {
	ps := `
$res = @()
$nics = Get-NetAdapter -Physical -ErrorAction SilentlyContinue | Where-Object { $_.Status -eq 'Up' }
foreach ($n in $nics) {
  $regPath = "HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\$($n.InterfaceGuid)"
  $reg = Get-ItemProperty -Path $regPath -ErrorAction SilentlyContinue
  $staticNs = ""
  if ($reg -and $reg.NameServer) { $staticNs = "$($reg.NameServer)".Trim() }
  $isDhcp = ($staticNs -eq "")
  $servers = @()
  if (-not $isDhcp) {
    $servers = @($staticNs -split '[,\s]+' | Where-Object { $_ -ne '' })
  }
  $res += [PSCustomObject]@{ alias = $n.Name; isDhcp = $isDhcp; serversIpv4 = $servers }
}
ConvertTo-Json -InputObject $res -Compress
`
	out, err := runHidden(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", ps)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(out)
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "{") {
		var single AdapterBackup
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, err
		}
		return []AdapterBackup{single}, nil
	}
	var list []AdapterBackup
	if err := json.Unmarshal([]byte(trimmed), &list); err != nil {
		return nil, err
	}
	return list, nil
}

func flushWindowsDNS(ctx context.Context) {
	_, _ = runHidden(ctx, "ipconfig", "/flushdns")
}

func escapePSString(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func runHidden(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return "", err
		}
		return "", fmt.Errorf("%s", msg)
	}
	return string(out), nil
}
