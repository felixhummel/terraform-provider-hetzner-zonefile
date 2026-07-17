# Terraform Provider for Hetzner Zonefiles
WARNING: This is vibe-coded. It would not exist otherwise. See [docs/superpowers/]().

Manage an entire [Hetzner DNS](https://docs.hetzner.cloud/reference/cloud#zones) zone
as a single BIND zonefile, instead of composing `hcloud_zone` and many
`hcloud_zone_rrset` resources:

```hcl
terraform {
  required_providers {
    hetznerzone = {
      source = "felixhummel/hetznerzone"
    }
  }
}

provider "hetznerzone" {} # token from HCLOUD_TOKEN, or token = "..."

resource "hetznerzone_file" "example" {
  content = file("${path.module}/example.com.zone")
}
```

The zone name comes from the `$ORIGIN` directive (required). Comparison is
semantic: formatting, record order, comments, and the Hetzner-managed SOA
serial never cause diffs, while real record changes — including edits made in
the Hetzner console — show up as honest drift.
This is made possible by [miekg/dns: DNS library in Go](https://github.com/miekg/dns).

## Attributes

| Attribute | Type | Description |
|---|---|---|
| `content` | string, required | BIND zonefile with `$ORIGIN` |
| `labels` | map(string), optional | Hetzner zone labels |
| `delete_protection` | bool, optional | must be `false` before destroy |
| `id` | computed | zone ID |
| `name` | computed | zone name from `$ORIGIN`; change forces replacement |
| `authoritative_nameservers` | computed list | assigned Hetzner nameservers |

## Import

    terraform import hetznerzone_file.example example.com

## Local development

    make install

`~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides {
    "felixhummel/hetznerzone" = "/home/felix/go/bin"
  }
  direct {}
}
```

## Testing

    make test                     # unit tests, no network
    HCLOUD_TOKEN=... make testacc # acceptance tests against the real API

## Implementation notes

Built on the official [hcloud-go](https://github.com/hetznercloud/hcloud-go)
client and its zonefile
[export](https://docs.hetzner.cloud/reference/cloud#zones-export-a-zone-file) /
[import](https://docs.hetzner.cloud/reference/cloud#zone-actions-import-a-zone-file)
endpoints, with [miekg/dns](https://github.com/miekg/dns) for semantic
zonefile comparison. Structure follows the official
[terraform-provider-hcloud](https://github.com/hetznercloud/terraform-provider-hcloud).
