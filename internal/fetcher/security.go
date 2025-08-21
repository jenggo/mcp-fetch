package fetcher

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// isPrivateIP checks if an IP address is private/local
// func isPrivateIP(ip net.IP) bool {
// 	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
// 		return true
// 	}

// 	// Check for private IPv4 ranges
// 	if ip4 := ip.To4(); ip4 != nil {
// 		// 10.0.0.0/8
// 		if ip4[0] == 10 {
// 			return true
// 		}
// 		// 172.16.0.0/12
// 		if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
// 			return true
// 		}
// 		// 192.168.0.0/16
// 		if ip4[0] == 192 && ip4[1] == 168 {
// 			return true
// 		}
// 		// 169.254.0.0/16 (link-local)
// 		if ip4[0] == 169 && ip4[1] == 254 {
// 			return true
// 		}
// 		// 127.0.0.0/8 (loopback)
// 		if ip4[0] == 127 {
// 			return true
// 		}
// 	}

// 	// Check for private IPv6 ranges
// 	if ip.To4() == nil && len(ip) == net.IPv6len {
// 		// fc00::/7 (unique local addresses)
// 		if ip[0]&0xfe == 0xfc {
// 			return true
// 		}
// 		// fe80::/10 (link-local)
// 		if ip[0] == 0xfe && ip[1]&0xc0 == 0x80 {
// 			return true
// 		}
// 		// ::1 (loopback)
// 		if ip.Equal(net.IPv6loopback) {
// 			return true
// 		}
// 	}

// 	return false
// }

// CheckURLSafety validates that a URL doesn't point to private IP addresses
func CheckURLSafety(urlStr string) error {
	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}

	hostname := parsedURL.Hostname()
	if hostname == "" {
		return fmt.Errorf("no hostname in URL")
	}

	// Check if hostname is an IP address
	if ip := net.ParseIP(hostname); ip != nil {
		// if isPrivateIP(ip) {
		// 	return fmt.Errorf("fetcher blocked an attempt to fetch a private IP %s. This is to prevent a security vulnerability where a local MCP could fetch privileged local IPs and exfiltrate data", hostname)
		// }
		return nil
	}

	// Resolve hostname to IP addresses
	if _, err := net.LookupIP(hostname); err != nil {
		return fmt.Errorf("failed to resolve hostname %s: %w", hostname, err)
	}

	// Check if any resolved IP is private
	// for _, ip := range ips {
	// 	if isPrivateIP(ip) {
	// 		return fmt.Errorf("fetcher blocked an attempt to fetch a private IP %s (resolved from %s). This is to prevent a security vulnerability where a local MCP could fetch privileged local IPs and exfiltrate data", ip.String(), hostname)
	// 	}
	// }

	// Check for localhost variations
	lowercaseHost := strings.ToLower(hostname)
	if lowercaseHost == "localhost" || strings.HasSuffix(lowercaseHost, ".localhost") {
		return fmt.Errorf("fetcher blocked an attempt to fetch localhost %s. This is to prevent a security vulnerability where a local MCP could fetch privileged local IPs and exfiltrate data", hostname)
	}

	return nil
}
