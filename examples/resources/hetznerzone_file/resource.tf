resource "hetznerzone_file" "example" {
  content = <<-EOT
    $ORIGIN example.com.
    $TTL 600
    ; SOA record (serial is managed by Hetzner)
    @	IN	SOA	hydrogen.ns.hetzner.com. dns.hetzner.com. 1 86400 10800 3600000 3600
    ; NS records
    @	IN	NS	helium.ns.hetzner.de.
    @	IN	NS	hydrogen.ns.hetzner.com.
    @	IN	NS	oxygen.ns.hetzner.com.
    ; A records
    *	IN	A	127.0.0.1
    @	IN	A	127.0.0.1
  EOT

  labels            = { managed = "terraform" }
  delete_protection = true
}
