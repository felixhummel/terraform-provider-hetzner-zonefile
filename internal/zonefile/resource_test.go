package zonefile_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"

	"github.com/felixhummel/terraform-provider-hetznerzone/internal/provider"
)

var protoV6Factories = map[string]func() (tfprotov6.ProviderServer, error){
	"hetznerzone": providerserver.NewProtocol6WithError(provider.New("test")()),
}

func preCheck(t *testing.T) {
	if os.Getenv("HCLOUD_TOKEN") == "" {
		t.Fatal("HCLOUD_TOKEN must be set for acceptance tests")
	}
}

func apiClient() *hcloud.Client {
	return hcloud.NewClient(hcloud.WithToken(os.Getenv("HCLOUD_TOKEN")))
}

func testZoneName() string {
	// Two-label registrable domain required: the API rejects .example and
	// subdomain zones (tf-acc-1.foo.de) with "unsupported tld".
	return fmt.Sprintf("tf-acc-%06d.de", rand.IntN(1000000))
}

func checkDestroy(s *terraform.State) error {
	client := apiClient()
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "hetznerzone_file" {
			continue
		}
		zone, _, err := client.Zone.Get(context.Background(), rs.Primary.Attributes["name"])
		if err != nil {
			return err
		}
		if zone != nil {
			return fmt.Errorf("zone %s still exists", rs.Primary.Attributes["name"])
		}
	}
	return nil
}

// configHandwritten is the user-formatted config: relative names, tabs,
// comments, implicit TTLs.
func configHandwritten(name string) string {
	return fmt.Sprintf(`
resource "hetznerzone_file" "test" {
  content = <<-EOT
    $ORIGIN %s.
    $TTL 600
    ; SOA
    @	IN	SOA	hydrogen.ns.hetzner.com. dns.hetzner.com. 1 86400 10800 3600000 3600
    ; NS
    @	IN	NS	helium.ns.hetzner.de.
    @	IN	NS	hydrogen.ns.hetzner.com.
    @	IN	NS	oxygen.ns.hetzner.com.
    ; records
    @	IN	A	127.0.0.1
    www	IN	A	127.0.0.2
  EOT
}
`, name)
}

// configReformatted describes the identical records with entirely different
// text: FQDNs, explicit TTLs, different order, different SOA serial.
func configReformatted(name string) string {
	return fmt.Sprintf(`
resource "hetznerzone_file" "test" {
  content = <<-EOT
    $ORIGIN %[1]s.
    www.%[1]s. 600 IN A 127.0.0.2
    %[1]s. 600 IN A 127.0.0.1
    %[1]s. 600 IN NS oxygen.ns.hetzner.com.
    %[1]s. 600 IN NS hydrogen.ns.hetzner.com.
    %[1]s. 600 IN NS helium.ns.hetzner.de.
    %[1]s. 600 IN SOA hydrogen.ns.hetzner.com. dns.hetzner.com. 99 86400 10800 3600000 3600
  EOT
}
`, name)
}

// configUpdated changes www's address and adds labels + protection knob.
func configUpdated(name string, protection bool) string {
	return fmt.Sprintf(`
resource "hetznerzone_file" "test" {
  content = <<-EOT
    $ORIGIN %s.
    $TTL 600
    @	IN	SOA	hydrogen.ns.hetzner.com. dns.hetzner.com. 1 86400 10800 3600000 3600
    @	IN	NS	helium.ns.hetzner.de.
    @	IN	NS	hydrogen.ns.hetzner.com.
    @	IN	NS	oxygen.ns.hetzner.com.
    @	IN	A	127.0.0.1
    www	IN	A	127.0.0.3
  EOT

  labels            = { env = "acctest" }
  delete_protection = %t
}
`, name, protection)
}

func TestAccZoneFile_lifecycle(t *testing.T) {
	name := testZoneName()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheck(t) },
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configHandwritten(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hetznerzone_file.test", "name", name),
					resource.TestCheckResourceAttrSet("hetznerzone_file.test", "id"),
					resource.TestCheckResourceAttr("hetznerzone_file.test", "delete_protection", "false"),
					resource.TestCheckResourceAttrSet("hetznerzone_file.test", "authoritative_nameservers.0"),
				),
			},
			{
				// The core promise: a total reformat plans NO changes.
				Config:   configReformatted(name),
				PlanOnly: true,
			},
			{
				// A real record change plans an update, applies, converges.
				Config: configUpdated(name, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("hetznerzone_file.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("hetznerzone_file.test", "labels.env", "acctest"),
			},
			{
				ResourceName:            "hetznerzone_file.test",
				ImportState:             true,
				ImportStateId:           name,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"content"}, // export text differs from config text
			},
			{
				Config: configUpdated(name, true),
				Check:  resource.TestCheckResourceAttr("hetznerzone_file.test", "delete_protection", "true"),
			},
			{
				// Protection off again so destroy at test end succeeds.
				Config: configUpdated(name, false),
			},
		},
	})
}

func TestAccZoneFile_driftDetection(t *testing.T) {
	name := testZoneName()

	drifted := fmt.Sprintf(`$ORIGIN %s.
$TTL 600
@   IN SOA hydrogen.ns.hetzner.com. dns.hetzner.com. 1 86400 10800 3600000 3600
@   IN NS  helium.ns.hetzner.de.
@   IN NS  hydrogen.ns.hetzner.com.
@   IN NS  oxygen.ns.hetzner.com.
@   IN A   127.0.0.1
www IN A   6.6.6.6
`, name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheck(t) },
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configHandwritten(name),
			},
			{
				// Simulate a console edit, then expect the plan to repair it.
				PreConfig: func() {
					client := apiClient()
					ctx := context.Background()
					zone, _, err := client.Zone.Get(ctx, name)
					if err != nil || zone == nil {
						t.Fatalf("fetching zone for drift: %v", err)
					}
					action, _, err := client.Zone.ImportZonefile(ctx, zone, hcloud.ZoneImportZonefileOpts{Zonefile: drifted})
					if err != nil {
						t.Fatalf("injecting drift: %v", err)
					}
					if err := client.Action.WaitFor(ctx, action); err != nil {
						t.Fatalf("waiting for drift import: %v", err)
					}
				},
				Config: configHandwritten(name),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("hetznerzone_file.test", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				Config:   configHandwritten(name),
				PlanOnly: true, // converged again
			},
		},
	})
}

func TestAccZoneFile_replaceOnOriginChange(t *testing.T) {
	name1 := testZoneName()
	name2 := testZoneName()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheck(t) },
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             checkDestroy,
		Steps: []resource.TestStep{
			{
				Config: configHandwritten(name1),
			},
			{
				Config: configHandwritten(name2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("hetznerzone_file.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.TestCheckResourceAttr("hetznerzone_file.test", "name", name2),
			},
		},
	})
}
