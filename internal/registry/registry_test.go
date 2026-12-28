package registry

import (
	"testing"

	"github.com/zonedb/zonedb"
)

func TestMissingServers(t *testing.T) {
	for _, tld := range []string{"es", "com.es", "pt", "com.tn"} {
		if server, _ := Services(tld); server == "" {
			t.Errorf("Expected a server for .%v", tld)
		}
	}
	for tld := range missingServers {
		zone := zonedb.PublicZone(tld)
		if zone == nil || zone.Domain != tld {
			t.Errorf(".%v is not a TLD in zonedb", tld)
		} else if zone.WhoisServer() != "" || len(zone.RDAPURLs()) > 0 {
			t.Errorf("zonedb has a server for .%v now, so remove this one", tld)
		}
	}
}
