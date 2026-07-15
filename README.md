# Terraform Provider for Hetzner Zonefiles - hetznerzone
Instead of managing [hcloud_zone](https://registry.terraform.io/providers/hetznercloud/hcloud/latest/docs/resources/zone) and multiple [hcloud_zone_rrset](https://registry.terraform.io/providers/hetznercloud/hcloud/latest/docs/resources/zone_rrset) records, manage a single `hetznerzone_file` record like this:
```
resource "hetznerzone_file" {
    content <<EOT
$ORIGIN example.com.
$TTL 600
; SOA Records
@		IN	SOA	hydrogen.ns.hetzner.com. dns.hetzner.com. 2022051906 86400 10800 3600000 3600
; NS Records
@		IN	NS	helium.ns.hetzner.de.
@		IN	NS	hydrogen.ns.hetzner.com.
@		IN	NS	oxygen.ns.hetzner.com.
; A Records
*		IN	A	127.0.0.1
@		IN	A	127.0.0.1
; AAAA Records
*		IN	AAAA	::1
@		IN	AAAA	::1
EOT
```


## Implementation Notes
Uses the official Hetzner Cloud API endpoints to

- [Export a Zone file](https://docs.hetzner.cloud/reference/cloud#tag/zones/get_zone_zonefile)
- [Import a Zone file](https://docs.hetzner.cloud/reference/cloud#tag/zone-actions/import_zone_zonefile)
