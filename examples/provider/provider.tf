terraform {
  required_providers {
    hetznerzone = {
      source = "felixhummel/hetznerzone"
    }
  }
}

# Token from the HCLOUD_TOKEN environment variable, or set token = "...".
provider "hetznerzone" {}
