package httpapi

import (
	"fmt"
	"net"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
)

func fullAccess(pol policy.Policy, pr contracts.Principal) bool {
	if pr.IsDelegated() {
		return false
	}
	all := map[string]bool{}
	for _, name := range pol.RoleNames() {
		rd, _ := pol.Role(name)
		for _, c := range rd.Capabilities {
			all[c] = true
		}
	}
	for _, role := range pr.Roles {
		rd, ok := pol.Role(role)
		if !ok || rd.Scope != "all" {
			continue
		}
		have := map[string]bool{}
		for _, c := range rd.Capabilities {
			have[c] = true
		}
		if len(have) == len(all) {
			return true
		}
	}
	return false
}

func checkListenAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("địa chỉ nghe %q: %w", addr, err)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("địa chỉ nghe %q không phải loopback: chế độ -dev chỉ được nghe 127.0.0.1 / ::1 / localhost", addr)
}

func loopbackHost(hostHeader string) bool {
	host := hostHeader
	if h, _, err := net.SplitHostPort(hostHeader); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
