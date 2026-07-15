# The Name `hetznerzone`
Terraform infers the provider from the first part of a resource, i.e. `hetznerzone_file` results in an implicit provider `hetznerzone`.
I originally considered `hetzner_zonefile` as the resource name, but that would implicitly name the provider `hetzner`, which would be too broad.
That's how `hetznerzone` came to be.
The logical conclution for the Zonefile resource was thus `hetznerzone_file`.
Also `hetznerzone_zonefile` looks really weird. ;)
