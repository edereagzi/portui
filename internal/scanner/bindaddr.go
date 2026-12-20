package scanner

import (
	"net/netip"
	"strings"

	"github.com/edereagzi/portui/internal/listener"
)

// bindAddress turns the local host of a listening socket, as a scan reports
// it, into the canonical Bind Address both scanning paths share: a bare host
// (no port, no brackets) in canonical form. The wildcard, which macOS reports
// as * for both families, becomes 0.0.0.0 or :: depending on family, which
// therefore has to come from the scan. When the scan gave no family, it is
// taken from the address. An IPv4-mapped IPv6 address is kept as reported:
// the library already prints it as plain IPv4 on Linux and Windows, and
// unmapping lsof's form would make it look like an IPv4 socket's address.
func bindAddress(host string, family listener.Family) (string, listener.Family) {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}

	if host == "" || host == "*" {
		if family == listener.IPv6 {
			return "::", family
		}
		return "0.0.0.0", family
	}

	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host, family
	}
	if family == listener.FamilyUnknown {
		if addr.Is4() {
			family = listener.IPv4
		} else {
			family = listener.IPv6
		}
	}
	return addr.String(), family
}
