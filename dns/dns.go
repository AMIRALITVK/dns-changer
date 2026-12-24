package dns

import (
	"runtime"
	"strings"
)

type Manager interface {
	SetDNS(servers []string) error
	RemoveDNS() error
	// FlushDNSCache() error
	GetCurrentDNS() ([]string, error)
	GetActiveInterface() (string, error)
}

func GetPlatform() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	case "windows":
		return "Windows"
	default:
		return runtime.GOOS
	}
}

func ValidateIP(ip string) bool {
	parts := strings.Split(ip, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if len(p) == 0 || len(p) > 3 {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}
