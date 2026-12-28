// Package registry tells which servers know about the domains under a TLD
package registry

import (
	"strings"

	"github.com/zonedb/zonedb"
)

// serviceOverrides replaces services that are wrong in zonedb v1.0.5802. The
// ones listed there say "not found" for registered names, so those would be
// shown as available. An empty rdapURL keeps the one from zonedb. An entry also
// applies to the zones below it.
var serviceOverrides = map[string]struct{ server, rdapURL string }{
	// The replies of zonedb's whois-server can't be parsed, and its RDAP server
	// says "not found"
	"ac.uk":   {"whois.nic.ac.uk", "https://rdap.centralnic.com/ac.uk/"},
	"co.no":   {"whois.centralnic.com", ""},
	"in.net":  {"whois.nic.in.net", "https://rdap.radix.host/rdap/"},
	"mex.com": {"whois.centralnic.com", ""},
	"tv":      {"whois.nic.tv", ""},
	"tw":      {"whois.twnic.net.tw", ""}, // zonedb's belongs to APNIC
}

// missingServers holds whois-servers of TLDs that zonedb v1.0.5802 has no server
// for, although earlier versions did. IANA lists all of them. Some only answer
// clients from certain networks.
var missingServers = map[string]string{
	"bw":           "whois.nic.net.bw",
	"es":           "whois.nic.es",
	"kn":           "whois.nic.kn",
	"mw":           "whois.nic.mw",
	"mz":           "whois.nic.mz",
	"nc":           "whois.nc",
	"pt":           "whois.dns.pt",
	"sm":           "whois.nic.sm",
	"sy":           "whois.tld.sy",
	"tg":           "whois.nic.tg",
	"tn":           "whois.ati.tn",
	"xn--90ais":    "whois.cctld.by", // .бел
	"xn--l1acc":    "whois.mn",       // .мон
	"xn--ogbpf8fl": "whois.tld.sy",   // .سورية
}

// Services returns the whois-server and RDAP base URL for the names directly
// under a TLD, or a zone such as co.uk. Either is empty if unknown.
func Services(tld string) (server, rdapURL string) {
	zone := zonedb.PublicZone(tld)
	if zone == nil {
		return "", ""
	}
	if urls := zone.RDAPURLs(); len(urls) > 0 {
		rdapURL = urls[0]
	}
	server = zone.WhoisServer()
	for suffix := zone.Domain; suffix != ""; _, suffix, _ = strings.Cut(suffix, ".") {
		if override, ok := serviceOverrides[suffix]; ok {
			server = override.server
			if override.rdapURL != "" {
				rdapURL = override.rdapURL
			}
			break
		}
	}
	if server == "" && rdapURL == "" {
		server = missingServers[zone.Domain[strings.LastIndex(zone.Domain, ".")+1:]]
	}
	return server, rdapURL
}
