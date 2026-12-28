package dpi

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/AlimIcten/kademe/internal/model"
)

const (
	// DefaultQueueNum is the isolated NFQUEUE number used by nfqws on Linux.
	DefaultQueueNum = 200
	// DefaultDesyncMark matches nfqws's default fwmark for loop prevention.
	DefaultDesyncMark = "0x40000000"
)

// AllPresets returns curated Zapret DPI profiles tailored for Turkish ISPs.
func AllPresets() []model.DPIPreset {
	return []model.DPIPreset{
		{
			ID:          "tr-genel",
			Name:        "Türkiye Genel",
			Description: "Dengeli multisplit ve badseq profili",
			LinuxArgs: []string{
				"--dpi-desync=fake,multisplit",
				"--dpi-desync-ttl=5",
				"--dpi-desync-fooling=badseq",
				"--dpi-desync-split-pos=1,sniext+1",
				"--dpi-desync-repeats=4",
			},
			WindowsArgs: []string{
				"--wf-tcp=80,443",
				"--wf-udp=443,50000-50099",
				"--filter-tcp=80",
				"--dpi-desync=fake,split2",
				"--dpi-desync-autottl=2",
				"--dpi-desync-fooling=md5sig",
				"--new",
				"--filter-tcp=443",
				"--dpi-desync=fake,multisplit",
				"--dpi-desync-split-pos=1,sniext+1",
				"--dpi-desync-fooling=badseq",
				"--dpi-desync-repeats=4",
				"--new",
				"--filter-udp=443",
				"--dpi-desync=fake",
				"--dpi-desync-repeats=6",
				"--new",
				"--filter-udp=50000-50099",
				"--filter-l7=discord,stun",
				"--dpi-desync=fake",
				"--dpi-desync-repeats=6",
			},
		},
		{
			ID:          "tr-tt",
			Name:        "Türk Telekom",
			Description: "TTL ve badseq öncelikli profil",
			LinuxArgs: []string{
				"--dpi-desync=fake,split2",
				"--dpi-desync-ttl=4",
				"--dpi-desync-fooling=badseq,md5sig",
				"--dpi-desync-repeats=6",
			},
			WindowsArgs: []string{
				"--wf-tcp=80,443",
				"--wf-udp=443,50000-50099",
				"--filter-tcp=80,443",
				"--dpi-desync=fake,split2",
				"--dpi-desync-ttl=4",
				"--dpi-desync-fooling=badseq,md5sig",
				"--dpi-desync-repeats=6",
				"--new",
				"--filter-udp=443,50000-50099",
				"--dpi-desync=fake",
				"--dpi-desync-repeats=6",
			},
		},
		{
			ID:          "tr-superonline",
			Name:        "Superonline",
			Description: "Disorder2 ve sahte TTL profili",
			LinuxArgs: []string{
				"--dpi-desync=fake,disorder2",
				"--dpi-desync-ttl=3",
				"--dpi-desync-fooling=badseq",
				"--dpi-desync-split-pos=2",
				"--dpi-desync-repeats=6",
			},
			WindowsArgs: []string{
				"--wf-tcp=80,443",
				"--wf-udp=443,50000-50099",
				"--filter-tcp=80,443",
				"--dpi-desync=fake,disorder2",
				"--dpi-desync-ttl=3",
				"--dpi-desync-fooling=badseq",
				"--dpi-desync-split-pos=2",
				"--dpi-desync-repeats=6",
				"--new",
				"--filter-udp=443,50000-50099",
				"--dpi-desync=fake",
				"--dpi-desync-repeats=6",
			},
		},
		{
			ID:          "tr-alt",
			Name:        "Alternatif / Kablonet",
			Description: "Sahte TTL gerektirmeyen yalın multisplit",
			LinuxArgs: []string{
				"--dpi-desync=multisplit",
				"--dpi-desync-split-pos=1,midsld",
			},
			WindowsArgs: []string{
				"--wf-tcp=80,443",
				"--wf-udp=443,50000-50099",
				"--filter-tcp=80,443",
				"--dpi-desync=multisplit",
				"--dpi-desync-split-pos=1,midsld",
				"--new",
				"--filter-udp=443,50000-50099",
				"--dpi-desync=fake",
				"--dpi-desync-repeats=4",
			},
		},
	}
}

// GetPreset resolves a preset by ID. Returns an error for unknown IDs.
func GetPreset(id string) (model.DPIPreset, error) {
	for _, p := range AllPresets() {
		if p.ID == id {
			return p, nil
		}
	}
	return model.DPIPreset{}, fmt.Errorf("bilinmeyen DPI profili: %s", id)
}

// BuildLinuxArgs constructs the validated nfqws argument slice for a preset.
// If a fake TLS binary payload exists inside baseDir, it is appended safely.
func BuildLinuxArgs(preset model.DPIPreset, baseDir string) []string {
	args := []string{
		fmt.Sprintf("--qnum=%d", DefaultQueueNum),
		fmt.Sprintf("--dpi-desync-fwmark=%s", DefaultDesyncMark),
	}
	args = append(args, preset.LinuxArgs...)
	if fakeTLS := findPayload(baseDir, "tls_clienthello_www_google_com.bin"); fakeTLS != "" && preset.ID != "tr-alt" {
		args = append(args, "--dpi-desync-fake-tls="+fakeTLS)
	}
	return args
}

// BuildWindowsArgs constructs the validated winws.exe argument slice for a preset.
// If fake payload files exist inside baseDir, they are passed for improved reliability.
func BuildWindowsArgs(preset model.DPIPreset, baseDir string) []string {
	args := make([]string, 0, len(preset.WindowsArgs)+4)
	fakeTLS := findPayload(baseDir, "tls_clienthello_www_google_com.bin")
	fakeQUIC := findPayload(baseDir, "quic_initial_www_google_com.bin")

	for _, a := range preset.WindowsArgs {
		args = append(args, a)
		if fakeTLS != "" && preset.ID != "tr-alt" && a == "--filter-tcp=443" {
			args = append(args, "--dpi-desync-fake-tls="+fakeTLS)
		}
		if fakeQUIC != "" && a == "--filter-udp=443" {
			args = append(args, "--dpi-desync-fake-quic="+fakeQUIC)
		}
	}
	return args
}

func findPayload(baseDir, name string) string {
	if baseDir == "" {
		return ""
	}
	candidates := []string{
		filepath.Join(baseDir, name),
		filepath.Join(baseDir, "files", "fake", name),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}
