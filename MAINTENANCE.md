# Maintenance

## Release

Push a `v*` tag. `.github/workflows/release.yml` runs GoReleaser
(`.goreleaser.yml`), which builds, zips, writes `SHA256SUMS` plus the
registry manifest, GPG-signs the checksums and publishes a GitHub release.
The Terraform/OpenTofu registries pick the release up from there.

```
jj git fetch
jj bookmark set main -r <rev>
jj git push
git tag v0.1.0 main
git push origin v0.1.0
```

## One-time setup

### Signing key

The Terraform Registry accepts only RSA (or DSA) keys, not ECC.

```
gpg --quick-generate-key 'github-goreleaser <github-goreleaser@felixhummel.de>' rsa4096 sign never
```

The key has no passphrase; the workflow doesn't pass one.

### GitHub repo secret

```
gpg --armor --export-secret-keys github-goreleaser@felixhummel.de | gh secret set GPG_PRIVATE_KEY
```

`GITHUB_TOKEN` is provided by Actions; the workflow grants it `contents: write`.

### Registries

- Terraform Registry: add the public key
  (`gpg --armor --export github-goreleaser@felixhummel.de`) under
  User Settings → Signing Keys, then Publish → Provider → this repo
  (must be public and named `terraform-provider-*`).
- OpenTofu Registry: submit the provider and the same public key via issues on
  <https://github.com/opentofu/registry>.
