// Probe records how the Hetzner API transforms an imported zonefile. Run:
//
//	HCLOUD_TOKEN=... go run ./tools/probe
//
// It creates a throwaway zone, imports a zonefile containing SOA and NS
// records, exports it back, and prints both for comparison, then deletes
// the zone.
package main

import (
	"context"
	"fmt"
	"log"
	"math/rand/v2"
	"os"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"
)

func main() {
	token := os.Getenv("HCLOUD_TOKEN")
	if token == "" {
		log.Fatal("HCLOUD_TOKEN is required")
	}
	client := hcloud.NewClient(hcloud.WithToken(token))
	ctx := context.Background()

	// Two-label registrable domain required: the API rejects .example and
	// subdomain zones (tf-probe-1.foo.de) with "unsupported tld".
	name := fmt.Sprintf("tf-probe-%06d.de", rand.IntN(1000000))
	zonefile := fmt.Sprintf(`$ORIGIN %s.
$TTL 600
@   IN SOA hydrogen.ns.hetzner.com. dns.hetzner.com. 2022051906 86400 10800 3600000 3600
@   IN NS  helium.ns.hetzner.de.
@   IN NS  hydrogen.ns.hetzner.com.
@   IN NS  oxygen.ns.hetzner.com.
@   IN A   127.0.0.1
www IN A   127.0.0.2
`, name)

	fmt.Printf("=== creating zone %s ===\n=== imported zonefile ===\n%s\n", name, zonefile)

	result, _, err := client.Zone.Create(ctx, hcloud.ZoneCreateOpts{
		Name:     name,
		Mode:     hcloud.ZoneModePrimary,
		Zonefile: zonefile,
	})
	if err != nil {
		log.Fatalf("create: %v", err)
	}
	defer func() {
		if _, _, err := client.Zone.Delete(ctx, result.Zone); err != nil {
			log.Printf("cleanup failed, delete zone %s manually: %v", name, err)
		}
	}()
	if result.Action != nil {
		if err := client.Action.WaitFor(ctx, result.Action); err != nil {
			log.Fatalf("waiting for create: %v", err)
		}
	}

	export, _, err := client.Zone.ExportZonefile(ctx, result.Zone)
	if err != nil {
		log.Fatalf("export: %v", err)
	}
	fmt.Printf("=== exported zonefile ===\n%s\n", export.Zonefile)

	fmt.Println(`=== check the following ===
1. SOA: fields other than the serial changed?    -> exclude SOA from comparison
2. Apex NS: records added or removed vs import?  -> exclude apex NS from comparison
3. $ORIGIN directive present in the export?      -> informational (fallback exists)
4. Zone name ending in .example accepted?        -> else adjust test naming`)
}
