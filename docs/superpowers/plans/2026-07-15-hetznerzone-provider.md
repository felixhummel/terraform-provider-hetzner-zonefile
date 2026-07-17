# hetznerzone Provider Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Terraform provider `hetznerzone` with a single resource `hetznerzone_file` that manages an entire Hetzner DNS zone from one BIND zonefile, with semantic (formatting-insensitive) drift detection.

**Architecture:** Pure terraform-plugin-framework provider (protocol 6, no SDKv2). `internal/zonetext` is a pure Go package (no Terraform/Hetzner imports) that parses zonefiles with miekg/dns and compares canonical record sets; it also provides the custom `content` attribute type with `StringSemanticEquals`. `internal/zonefile` implements the resource CRUD against `hcloud-go/v2`. Spec: `docs/superpowers/specs/2026-07-15-hetznerzone-provider-design.md`.

**Tech Stack:** Go, terraform-plugin-framework v1.19.0, hcloud-go/v2 v2.44.0, miekg/dns v1.1.72, terraform-plugin-testing v1.16.0.

## Global Constraints

- Go module path: `github.com/felixhummel/terraform-provider-hetznerzone` (repo directory name differs — that is fine).
- Provider type name: `hetznerzone`. Resource type name: `hetznerzone_file`. Serve address: `registry.terraform.io/felixhummel/hetznerzone`.
- Dependency pins: `terraform-plugin-framework@v1.19.0`, `hcloud-go/v2@v2.44.0`, `miekg/dns@v1.1.72`, `terraform-plugin-testing@v1.16.0`. No terraform-plugin-sdk (v2), no mux.
- `internal/zonetext` must not import terraform-plugin-framework's resource packages, hcloud-go, or anything outside stdlib + miekg/dns + the framework type-system packages (`attr`, `attr/xattr`, `diag`, `types/basetypes`, `terraform-plugin-go/tftypes`).
- The SOA **serial** is always ignored in comparisons (Hetzner manages it).
- All comparisons happen on parsed records, never on raw text.
- Commit after every task with the trailer line: `Co-Authored-By: Claude Fable 5 <noreply@anthropic.com>`.
- Acceptance tests only run with `TF_ACC=1` and `HCLOUD_TOKEN` set; everything else must pass without network access.
- hcloud-go quirk: `GetByID`/`GetByName`/`Get` return `(nil, resp, nil)` — no error — when the zone does not exist. Always check `zone == nil`.

---

### Task 1: Module scaffold and provider skeleton

**Files:**
- Create: `go.mod` (via `go mod init`)
- Create: `.gitignore`
- Create: `Makefile`
- Create: `main.go`
- Create: `internal/provider/provider.go`
- Test: `internal/provider/provider_test.go`

**Interfaces:**
- Consumes: nothing (first task).
- Produces: `provider.New(version string) func() provider.Provider` (used by `main.go`, acceptance tests); `provider.TypeName = "hetznerzone"`; provider `Configure` stores `*hcloud.Client` in `resp.ResourceData`.

- [x] **Step 1: Initialize module and pin dependencies**

```bash
cd /home/felix/hacks/terraform-provider-hetzner-zonefile
go mod init github.com/felixhummel/terraform-provider-hetznerzone
go get github.com/hashicorp/terraform-plugin-framework@v1.19.0
go get github.com/hetznercloud/hcloud-go/v2@v2.44.0
go get github.com/miekg/dns@v1.1.72
go get github.com/hashicorp/terraform-plugin-testing@v1.16.0
```

Expected: `go.mod` created listing the four requirements.

- [x] **Step 2: Create `.gitignore`**

```gitignore
terraform-provider-hetznerzone
dist/
.terraform/
*.tfstate
*.tfstate.backup
.terraform.lock.hcl
```

- [x] **Step 3: Create `Makefile`**

```make
default: build

build:
	go build ./...

install:
	go install .

test:
	go test ./... -count=1

testacc:
	TF_ACC=1 go test ./internal/zonefile -v -count=1 -timeout 20m

docs:
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@v0.19.4 generate --provider-name hetznerzone

.PHONY: default build install test testacc docs
```

- [x] **Step 4: Write the failing provider test**

`internal/provider/provider_test.go`:

```go
package provider

import (
	"context"
	"testing"

	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"
)

func TestMetadata(t *testing.T) {
	p := New("test")()
	resp := &fwprovider.MetadataResponse{}
	p.Metadata(context.Background(), fwprovider.MetadataRequest{}, resp)

	if resp.TypeName != "hetznerzone" {
		t.Fatalf("expected type name %q, got %q", "hetznerzone", resp.TypeName)
	}
	if resp.Version != "test" {
		t.Fatalf("expected version %q, got %q", "test", resp.Version)
	}
}

func TestSchema(t *testing.T) {
	p := New("test")()
	resp := &fwprovider.SchemaResponse{}
	p.Schema(context.Background(), fwprovider.SchemaRequest{}, resp)

	for _, attr := range []string{"token", "endpoint"} {
		if _, ok := resp.Schema.Attributes[attr]; !ok {
			t.Errorf("missing provider attribute %q", attr)
		}
	}
}
```

- [x] **Step 5: Run test to verify it fails**

Run: `go test ./internal/provider/ -v`
Expected: FAIL to build with `undefined: New`.

- [x] **Step 6: Implement the provider**

`internal/provider/provider.go`:

```go
// Package provider implements the hetznerzone Terraform provider.
package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"
)

// TypeName is the provider type name and the prefix of all resource names.
const TypeName = "hetznerzone"

type ZoneProvider struct {
	version string
}

var _ provider.Provider = (*ZoneProvider)(nil)

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &ZoneProvider{version: version}
	}
}

func (p *ZoneProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = TypeName
	resp.Version = p.version
}

func (p *ZoneProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage Hetzner DNS zones as single BIND zonefiles.",
		Attributes: map[string]schema.Attribute{
			"token": schema.StringAttribute{
				MarkdownDescription: "Hetzner Cloud API token. Falls back to the `HCLOUD_TOKEN` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "Hetzner Cloud API endpoint. Overrides the default `https://api.hetzner.cloud/v1`.",
				Optional:            true,
			},
		},
	}
}

type providerModel struct {
	Token    types.String `tfsdk:"token"`
	Endpoint types.String `tfsdk:"endpoint"`
}

func (p *ZoneProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	token := data.Token.ValueString()
	if token == "" {
		token = os.Getenv("HCLOUD_TOKEN")
	}
	if token == "" {
		resp.Diagnostics.AddError(
			"Missing API token",
			"Set the provider `token` attribute or the HCLOUD_TOKEN environment variable.",
		)
		return
	}

	opts := []hcloud.ClientOption{
		hcloud.WithToken(token),
		hcloud.WithApplication("terraform-provider-hetznerzone", p.version),
	}
	if endpoint := data.Endpoint.ValueString(); endpoint != "" {
		opts = append(opts, hcloud.WithEndpoint(endpoint))
	}

	client := hcloud.NewClient(opts...)
	resp.ResourceData = client
	resp.DataSourceData = client
}

func (p *ZoneProvider) Resources(_ context.Context) []func() resource.Resource {
	// The hetznerzone_file resource is registered in a later task.
	return nil
}

func (p *ZoneProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}
```

- [x] **Step 7: Create `main.go`**

```go
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/felixhummel/terraform-provider-hetznerzone/internal/provider"
)

// version is set by goreleaser at release time via ldflags.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run the provider with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/felixhummel/hetznerzone",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

- [x] **Step 8: Tidy, test, build**

```bash
go mod tidy
go test ./... -count=1
go build ./...
```

Expected: `TestMetadata` and `TestSchema` PASS, build succeeds.

- [x] **Step 9: Commit**

```bash
git add go.mod go.sum .gitignore Makefile main.go internal/provider/
git commit -m "feat: provider skeleton with token/endpoint configuration

Co-Authored-By: Claude Fable 5 <noreply@anthropic.com>"
```

---

### Task 2: zonetext.Origin — zone name extraction

**Files:**
- Create: `internal/zonetext/origin.go`
- Test: `internal/zonetext/origin_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `func Origin(zonefile string) (string, error)` — returns the zone name from the first `$ORIGIN` directive, lowercase, without trailing dot (`"example.com"`). Errors when the directive is missing, malformed, or names the root zone.

- [x] **Step 1: Write the failing tests**

`internal/zonetext/origin_test.go`:

```go
package zonetext

import (
	"strings"
	"testing"
)

func TestOrigin(t *testing.T) {
	tests := []struct {
		name     string
		zonefile string
		want     string
		wantErr  string // substring of the expected error, empty means success
	}{
		{
			name:     "basic",
			zonefile: "$ORIGIN example.com.\n$TTL 600\n@ IN A 127.0.0.1\n",
			want:     "example.com",
		},
		{
			name:     "lowercase directive",
			zonefile: "$origin example.com.\n",
			want:     "example.com",
		},
		{
			name:     "uppercase name is lowered",
			zonefile: "$ORIGIN EXAMPLE.COM.\n",
			want:     "example.com",
		},
		{
			name:     "no trailing dot",
			zonefile: "$ORIGIN example.com\n",
			want:     "example.com",
		},
		{
			name:     "trailing comment",
			zonefile: "$ORIGIN example.com. ; the zone\n",
			want:     "example.com",
		},
		{
			name:     "directive after records",
			zonefile: "www.example.com. 600 IN A 127.0.0.1\n$ORIGIN example.com.\n",
			want:     "example.com",
		},
		{
			name:     "indented directive",
			zonefile: "  $ORIGIN example.com.\n",
			want:     "example.com",
		},
		{
			name:     "missing directive",
			zonefile: "@ IN A 127.0.0.1\n",
			wantErr:  "$ORIGIN",
		},
		{
			name:     "empty input",
			zonefile: "",
			wantErr:  "$ORIGIN",
		},
		{
			name:     "bare directive without name",
			zonefile: "$ORIGIN\n",
			wantErr:  "malformed",
		},
		{
			name:     "directive with two names",
			zonefile: "$ORIGIN example.com. example.org.\n",
			wantErr:  "malformed",
		},
		{
			name:     "root zone",
			zonefile: "$ORIGIN .\n",
			wantErr:  "root zone",
		},
		{
			name:     "ORIGINAL is not a directive",
			zonefile: "$ORIGINAL example.com.\n",
			wantErr:  "$ORIGIN",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Origin(tt.zonefile)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got name %q", tt.wantErr, got)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected error containing %q, got %q", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
```

- [x] **Step 2: Run test to verify it fails**

Run: `go test ./internal/zonetext/ -v`
Expected: FAIL to build with `undefined: Origin`.

- [x] **Step 3: Implement Origin**

`internal/zonetext/origin.go`:

```go
// Package zonetext parses and compares BIND zonefile text. It is pure: it
// must not import hcloud-go or the framework's resource machinery, so every
// comparison rule stays unit-testable without network or Terraform.
package zonetext

import (
	"bufio"
	"errors"
	"fmt"
	"strings"
)

const originDirective = "$ORIGIN"

// Origin returns the zone name from the first $ORIGIN directive: lowercase,
// without the trailing dot (e.g. "example.com"). The directive is matched
// case-insensitively, like miekg/dns does.
func Origin(zonefile string) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(zonefile))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if len(line) < len(originDirective) || !strings.EqualFold(line[:len(originDirective)], originDirective) {
			continue
		}
		rest := line[len(originDirective):]
		if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
			continue // e.g. $ORIGINAL — a different token
		}
		if i := strings.Index(rest, ";"); i >= 0 {
			rest = rest[:i]
		}
		fields := strings.Fields(rest)
		if len(fields) != 1 {
			return "", fmt.Errorf("malformed $ORIGIN directive: %q", line)
		}
		name := strings.ToLower(strings.TrimSuffix(fields[0], "."))
		if name == "" {
			return "", errors.New("$ORIGIN names the root zone, which is not supported")
		}
		return name, nil
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", errors.New("zonefile must contain an $ORIGIN directive")
}
```

- [x] **Step 4: Run test to verify it passes**

Run: `go test ./internal/zonetext/ -v`
Expected: PASS (all `TestOrigin` subtests).

- [x] **Step 5: Commit**

```bash
git add internal/zonetext/
git commit -m "feat: extract zone name from \$ORIGIN directive

Co-Authored-By: Claude Fable 5 <noreply@anthropic.com>"
```

---

### Task 3: zonetext.Canonical and zonetext.Equal — semantic comparison

**Files:**
- Create: `internal/zonetext/compare.go`
- Test: `internal/zonetext/compare_test.go`

**Interfaces:**
- Consumes: `Origin` from Task 2.
- Produces:
  - `func Canonical(zonefile, fallbackOrigin string) ([]string, error)` — sorted canonical record strings. Uses the file's `$ORIGIN`; when absent, `fallbackOrigin` (zone name without trailing dot); when both absent, error.
  - `func Equal(a, b, fallbackOrigin string) (bool, error)` — record-set equality under Canonical's rules.

The `fallbackOrigin` exists because Hetzner's export may omit `$ORIGIN`; the resource's Read knows the zone name and passes it.

- [x] **Step 1: Write the failing tests**

`internal/zonetext/compare_test.go`:

```go
package zonetext

import "testing"

// handwritten is the README-style zonefile a user would write.
const handwritten = `$ORIGIN example.com.
$TTL 600
; SOA record
@	IN	SOA	hydrogen.ns.hetzner.com. dns.hetzner.com. 2022051906 86400 10800 3600000 3600
; NS records
@	IN	NS	helium.ns.hetzner.de.
@	IN	NS	hydrogen.ns.hetzner.com.
; A records
www	IN	A	127.0.0.1
@	IN	A	127.0.0.1
mail	300	IN	A	10.0.0.1
@	IN	TXT	"v=spf1 -all"
`

// exportStyle is the same zone the way Hetzner would export it: explicit
// FQDNs and TTLs, sorted, comments stripped, SOA serial bumped.
const exportStyle = `$ORIGIN example.com.
example.com. 600 IN SOA hydrogen.ns.hetzner.com. dns.hetzner.com. 2026071501 86400 10800 3600000 3600
example.com. 600 IN NS helium.ns.hetzner.de.
example.com. 600 IN NS hydrogen.ns.hetzner.com.
example.com. 600 IN A 127.0.0.1
example.com. 600 IN TXT "v=spf1 -all"
mail.example.com. 300 IN A 10.0.0.1
www.example.com. 600 IN A 127.0.0.1
`

func TestEqual(t *testing.T) {
	tests := []struct {
		name           string
		a, b           string
		fallbackOrigin string
		want           bool
		wantErr        bool
	}{
		{
			name: "formatting and SOA serial differences are equal",
			a:    handwritten, b: exportStyle,
			want: true,
		},
		{
			name: "case differences in names are equal",
			a:    "$ORIGIN example.com.\n$TTL 600\nWWW IN A 127.0.0.1\n",
			b:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			want: true,
		},
		{
			name: "changed record value is not equal",
			a:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			b:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.2\n",
			want: false,
		},
		{
			name: "changed TTL is not equal",
			a:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			b:    "$ORIGIN example.com.\n$TTL 300\nwww IN A 127.0.0.1\n",
			want: false,
		},
		{
			name: "extra record is not equal",
			a:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			b:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\nftp IN A 127.0.0.1\n",
			want: false,
		},
		{
			name: "duplicate record count matters",
			a:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\nwww IN A 127.0.0.2\n",
			b:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			want: false,
		},
		{
			name: "TXT data case is significant",
			a:    "$ORIGIN example.com.\n$TTL 600\n@ IN TXT \"CaseSensitive\"\n",
			b:    "$ORIGIN example.com.\n$TTL 600\n@ IN TXT \"casesensitive\"\n",
			want: false,
		},
		{
			name:           "missing $ORIGIN uses the fallback",
			a:              "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			b:              "www.example.com. 600 IN A 127.0.0.1\n",
			fallbackOrigin: "example.com",
			want:           true,
		},
		{
			name:    "missing $ORIGIN without fallback errors",
			a:       "www.example.com. 600 IN A 127.0.0.1\n",
			b:       "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			wantErr: true,
		},
		{
			name:    "garbage errors",
			a:       "$ORIGIN example.com.\nthis is not a zonefile\n",
			b:       "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Equal(tt.a, tt.b, tt.fallbackOrigin)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("Equal() = %v, want %v", got, tt.want)
			}
		})
	}
}
```

- [x] **Step 2: Run test to verify it fails**

Run: `go test ./internal/zonetext/ -v -run TestEqual`
Expected: FAIL to build with `undefined: Equal`.

- [x] **Step 3: Implement Canonical and Equal**

`internal/zonetext/compare.go`:

```go
package zonetext

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/miekg/dns"
)

// Canonical parses a zonefile and returns one canonical string per record,
// sorted. Rules:
//   - owner names fully qualified and lowercased
//   - TTLs made explicit by the parser ($TTL and BIND inheritance)
//   - the SOA serial is zeroed: Hetzner bumps it on every import
//   - everything lowercased except TXT record data, which is case-sensitive
//
// The file's $ORIGIN wins; fallbackOrigin (zone name, no trailing dot) covers
// exports that omit the directive. $INCLUDE stays disabled (parser default),
// so no file system access can be smuggled in via content.
func Canonical(zonefile, fallbackOrigin string) ([]string, error) {
	origin, err := Origin(zonefile)
	if err != nil {
		if fallbackOrigin == "" {
			return nil, err
		}
		origin = fallbackOrigin
	}

	zp := dns.NewZoneParser(strings.NewReader(zonefile), dns.Fqdn(origin), "")

	var lines []string
	for rr, ok := zp.Next(); ok; rr, ok = zp.Next() {
		if soa, isSOA := rr.(*dns.SOA); isSOA {
			soa.Serial = 0
		}
		lines = append(lines, canonicalString(rr))
	}
	if err := zp.Err(); err != nil {
		return nil, fmt.Errorf("parsing zonefile: %w", err)
	}

	sort.Strings(lines)
	return lines, nil
}

// canonicalString renders a record for comparison. Lowercasing everything
// except TXT data trades a theoretical case-only-difference collision for
// robustness against case-insensitive DNS name handling.
func canonicalString(rr dns.RR) string {
	s := rr.String()
	if _, isTXT := rr.(*dns.TXT); isTXT {
		if i := strings.Index(s, "\t"); i >= 0 {
			return strings.ToLower(s[:i]) + s[i:]
		}
	}
	return strings.ToLower(s)
}

// Equal reports whether two zonefiles describe the same record set under
// Canonical's rules.
func Equal(a, b, fallbackOrigin string) (bool, error) {
	ca, err := Canonical(a, fallbackOrigin)
	if err != nil {
		return false, err
	}
	cb, err := Canonical(b, fallbackOrigin)
	if err != nil {
		return false, err
	}
	return slices.Equal(ca, cb), nil
}
```

- [x] **Step 4: Run test to verify it passes**

Run: `go test ./internal/zonetext/ -v`
Expected: PASS (all `TestOrigin` and `TestEqual` subtests).

- [x] **Step 5: Commit**

```bash
git add internal/zonetext/
git commit -m "feat: semantic zonefile comparison with canonical record sets

Co-Authored-By: Claude Fable 5 <noreply@anthropic.com>"
```

---

### Task 4: zonetext custom framework type

**Files:**
- Create: `internal/zonetext/type.go`
- Test: `internal/zonetext/type_test.go`

**Interfaces:**
- Consumes: `Canonical`, `Equal` from Task 3.
- Produces:
  - `type ZonefileType struct{ basetypes.StringType }` — attribute type for the `content` schema attribute.
  - `type ZonefileValue struct{ basetypes.StringValue }` — implements `basetypes.StringValuableWithSemanticEquals` (formatting-insensitive plan comparison) and `xattr.ValidateableAttribute` (config-time parse + `$ORIGIN` validation).
  - `func NewZonefileValue(v string) ZonefileValue`.
  - The resource model (Task 5) declares `Content zonetext.ZonefileValue`.

- [x] **Step 1: Write the failing tests**

`internal/zonetext/type_test.go`:

```go
package zonetext

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr/xattr"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

func TestStringSemanticEquals(t *testing.T) {
	ctx := context.Background()

	t.Run("formatting variants are semantically equal", func(t *testing.T) {
		v := NewZonefileValue(handwritten)
		equal, diags := v.StringSemanticEquals(ctx, NewZonefileValue(exportStyle))
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if !equal {
			t.Fatal("expected semantic equality")
		}
	})

	t.Run("different records are not equal", func(t *testing.T) {
		v := NewZonefileValue("$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n")
		equal, diags := v.StringSemanticEquals(ctx, NewZonefileValue("$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.2\n"))
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if equal {
			t.Fatal("expected inequality")
		}
	})

	t.Run("unparseable content falls back to inequality without diagnostics", func(t *testing.T) {
		v := NewZonefileValue("no origin here\n")
		equal, diags := v.StringSemanticEquals(ctx, NewZonefileValue(handwritten))
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if equal {
			t.Fatal("expected inequality for unparseable content")
		}
	})
}

func TestValidateAttribute(t *testing.T) {
	ctx := context.Background()
	req := xattr.ValidateAttributeRequest{Path: path.Root("content")}

	t.Run("valid zonefile passes", func(t *testing.T) {
		resp := &xattr.ValidateAttributeResponse{}
		NewZonefileValue(handwritten).ValidateAttribute(ctx, req, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
		}
	})

	t.Run("missing $ORIGIN fails", func(t *testing.T) {
		resp := &xattr.ValidateAttributeResponse{}
		NewZonefileValue("www.example.com. 600 IN A 127.0.0.1\n").ValidateAttribute(ctx, req, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a validation error")
		}
	})

	t.Run("parse error fails", func(t *testing.T) {
		resp := &xattr.ValidateAttributeResponse{}
		NewZonefileValue("$ORIGIN example.com.\nthis is not a zonefile\n").ValidateAttribute(ctx, req, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected a validation error")
		}
	})

	t.Run("null and unknown are skipped", func(t *testing.T) {
		resp := &xattr.ValidateAttributeResponse{}
		ZonefileValue{}.ValidateAttribute(ctx, req, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
		}
	})
}
```

- [x] **Step 2: Run test to verify it fails**

Run: `go test ./internal/zonetext/ -v -run 'TestStringSemanticEquals|TestValidateAttribute'`
Expected: FAIL to build with `undefined: NewZonefileValue`.

- [x] **Step 3: Implement the custom type**

`internal/zonetext/type.go`:

```go
package zonetext

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/attr/xattr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// ZonefileType is a string type whose values compare as DNS record sets
// instead of as raw text.
type ZonefileType struct {
	basetypes.StringType
}

var _ basetypes.StringTypable = ZonefileType{}

func (t ZonefileType) Equal(o attr.Type) bool {
	other, ok := o.(ZonefileType)
	if !ok {
		return false
	}
	return t.StringType.Equal(other.StringType)
}

func (t ZonefileType) String() string {
	return "zonetext.ZonefileType"
}

func (t ZonefileType) ValueFromString(_ context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return ZonefileValue{StringValue: in}, nil
}

func (t ZonefileType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	attrValue, err := t.StringType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	stringValue, ok := attrValue.(basetypes.StringValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T", attrValue)
	}
	stringValuable, diags := t.ValueFromString(ctx, stringValue)
	if diags.HasError() {
		return nil, fmt.Errorf("converting StringValue to StringValuable: %v", diags)
	}
	return stringValuable, nil
}

func (t ZonefileType) ValueType(_ context.Context) attr.Value {
	return ZonefileValue{}
}

// ZonefileValue is the value type for ZonefileType.
type ZonefileValue struct {
	basetypes.StringValue
}

var (
	_ basetypes.StringValuableWithSemanticEquals = ZonefileValue{}
	_ xattr.ValidateableAttribute                = ZonefileValue{}
)

func NewZonefileValue(v string) ZonefileValue {
	return ZonefileValue{StringValue: basetypes.NewStringValue(v)}
}

func (v ZonefileValue) Type(_ context.Context) attr.Type {
	return ZonefileType{}
}

func (v ZonefileValue) Equal(o attr.Value) bool {
	other, ok := o.(ZonefileValue)
	if !ok {
		return false
	}
	return v.StringValue.Equal(other.StringValue)
}

// StringSemanticEquals reports whether both values describe the same DNS
// record set. Unparseable content falls back to inequality so the ordinary
// text diff is shown instead of blocking the plan.
func (v ZonefileValue) StringSemanticEquals(_ context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	newValue, ok := newValuable.(ZonefileValue)
	if !ok {
		diags.AddError(
			"Semantic Equality Check Error",
			fmt.Sprintf("Expected zonetext.ZonefileValue, got %T. This is a bug in the provider.", newValuable),
		)
		return false, diags
	}

	equal, err := Equal(v.ValueString(), newValue.ValueString(), "")
	if err != nil {
		return false, nil
	}
	return equal, nil
}

// ValidateAttribute checks that configured content parses and contains
// $ORIGIN. It runs whenever Terraform converts the config value.
func (v ZonefileValue) ValidateAttribute(_ context.Context, req xattr.ValidateAttributeRequest, resp *xattr.ValidateAttributeResponse) {
	if v.IsNull() || v.IsUnknown() {
		return
	}
	if _, err := Canonical(v.ValueString(), ""); err != nil {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid zonefile",
			err.Error(),
		)
	}
}
```

- [x] **Step 4: Run test to verify it passes**

Run: `go test ./internal/zonetext/ -v`
Expected: PASS (all zonetext tests).

- [x] **Step 5: Commit**

```bash
git add internal/zonetext/
git commit -m "feat: zonefile attribute type with semantic equality and validation

Co-Authored-By: Claude Fable 5 <noreply@anthropic.com>"
```

---

### Task 5: Resource schema, model, and plan modification

**Files:**
- Create: `internal/zonefile/model.go`
- Create: `internal/zonefile/resource.go`
- Modify: `internal/provider/provider.go` (register the resource in `Resources`)
- Test: `internal/zonefile/schema_test.go`

**Interfaces:**
- Consumes: `zonetext.ZonefileType`, `zonetext.ZonefileValue`, `zonetext.Origin`.
- Produces:
  - `zonefile.NewResource() resource.Resource`, `zonefile.ResourceType = "hetznerzone_file"`.
  - `type model struct` with fields `ID types.Int64`, `Name types.String`, `Content zonetext.ZonefileValue`, `Labels types.Map`, `DeleteProtection types.Bool`, `AuthoritativeNameservers types.List` (tfsdk tags: `id`, `name`, `content`, `labels`, `delete_protection`, `authoritative_nameservers`).
  - `(m *model) applyZone(ctx, *hcloud.Zone) diag.Diagnostics` and `(m *model) labelMap(ctx) (map[string]string, diag.Diagnostics)` — used by Task 6's CRUD.
  - CRUD methods exist as compile-only stubs returning a "not implemented" error; Task 6 replaces them.

- [x] **Step 1: Write the failing schema test**

`internal/zonefile/schema_test.go`:

```go
package zonefile

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/felixhummel/terraform-provider-hetznerzone/internal/zonetext"
)

func TestSchema(t *testing.T) {
	r := NewResource()
	schemaResp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, schemaResp)

	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", schemaResp.Diagnostics)
	}

	attrs := schemaResp.Schema.Attributes
	for _, name := range []string{"id", "name", "content", "labels", "delete_protection", "authoritative_nameservers"} {
		if _, ok := attrs[name]; !ok {
			t.Errorf("missing attribute %q", name)
		}
	}

	if _, ok := attrs["content"].GetType().(zonetext.ZonefileType); !ok {
		t.Fatalf("content attribute type = %T, want zonetext.ZonefileType", attrs["content"].GetType())
	}

	if !attrs["content"].IsRequired() {
		t.Error("content must be required")
	}
	for _, name := range []string{"id", "name", "authoritative_nameservers"} {
		if !attrs[name].IsComputed() {
			t.Errorf("%s must be computed", name)
		}
	}
	if !attrs["delete_protection"].IsOptional() || !attrs["delete_protection"].IsComputed() {
		t.Error("delete_protection must be optional+computed (it has a default)")
	}
	if !attrs["labels"].IsOptional() {
		t.Error("labels must be optional")
	}
}

func TestMetadataName(t *testing.T) {
	r := NewResource()
	resp := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{}, resp)
	if resp.TypeName != "hetznerzone_file" {
		t.Fatalf("expected hetznerzone_file, got %q", resp.TypeName)
	}
}
```

- [x] **Step 2: Run test to verify it fails**

Run: `go test ./internal/zonefile/ -v`
Expected: FAIL to build with `undefined: NewResource`.

- [x] **Step 3: Implement the model**

`internal/zonefile/model.go`:

```go
package zonefile

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"

	"github.com/felixhummel/terraform-provider-hetznerzone/internal/zonetext"
)

type model struct {
	ID                       types.Int64            `tfsdk:"id"`
	Name                     types.String           `tfsdk:"name"`
	Content                  zonetext.ZonefileValue `tfsdk:"content"`
	Labels                   types.Map              `tfsdk:"labels"`
	DeleteProtection         types.Bool             `tfsdk:"delete_protection"`
	AuthoritativeNameservers types.List             `tfsdk:"authoritative_nameservers"`
}

// applyZone copies API zone fields into the model. Content is deliberately
// not touched here: it needs semantic comparison, which the callers own.
func (m *model) applyZone(ctx context.Context, zone *hcloud.Zone) diag.Diagnostics {
	var diags diag.Diagnostics

	m.ID = types.Int64Value(zone.ID)
	m.Name = types.StringValue(zone.Name)
	m.DeleteProtection = types.BoolValue(zone.Protection.Delete)

	// Keep null when the API has no labels and the prior value was null, so
	// an unset attribute does not flip between null and {}.
	if len(zone.Labels) == 0 && m.Labels.IsNull() {
		m.Labels = types.MapNull(types.StringType)
	} else {
		labels, d := types.MapValueFrom(ctx, types.StringType, zone.Labels)
		diags.Append(d...)
		m.Labels = labels
	}

	ns, d := types.ListValueFrom(ctx, types.StringType, zone.AuthoritativeNameservers.Assigned)
	diags.Append(d...)
	m.AuthoritativeNameservers = ns

	return diags
}

// labelMap converts the labels attribute for API calls. Null or unknown
// becomes an empty, non-nil map (the API treats that as "no labels").
func (m *model) labelMap(ctx context.Context) (map[string]string, diag.Diagnostics) {
	labels := map[string]string{}
	if m.Labels.IsNull() || m.Labels.IsUnknown() {
		return labels, nil
	}
	diags := m.Labels.ElementsAs(ctx, &labels, false)
	return labels, diags
}
```

- [x] **Step 4: Implement resource shell with schema and ModifyPlan**

`internal/zonefile/resource.go`:

```go
// Package zonefile implements the hetznerzone_file resource: a Hetzner DNS
// zone managed from a single BIND zonefile.
package zonefile

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"

	"github.com/felixhummel/terraform-provider-hetznerzone/internal/zonetext"
)

// ResourceType is the type name of the hetznerzone_file resource.
const ResourceType = "hetznerzone_file"

type Resource struct {
	client *hcloud.Client
}

var (
	_ resource.Resource                = (*Resource)(nil)
	_ resource.ResourceWithConfigure   = (*Resource)(nil)
	_ resource.ResourceWithModifyPlan  = (*Resource)(nil)
	_ resource.ResourceWithImportState = (*Resource)(nil)
)

func NewResource() resource.Resource {
	return &Resource{}
}

func (r *Resource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = ResourceType
}

func (r *Resource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return // provider not configured yet (e.g. during validate)
	}
	client, ok := req.ProviderData.(*hcloud.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected provider data",
			fmt.Sprintf("Expected *hcloud.Client, got %T. This is a bug in the provider.", req.ProviderData),
		)
		return
	}
	r.client = client
}

func (r *Resource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `Manages a Hetzner DNS zone from a single BIND zonefile.

The zone name is derived from the ` + "`$ORIGIN`" + ` directive, which is required.
Formatting differences between your file and Hetzner's export never cause diffs;
comparison happens on parsed records. The SOA serial is managed by Hetzner and
always ignored.`,
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				MarkdownDescription: "ID of the zone.",
				Computed:            true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Zone name, derived from `$ORIGIN` (without trailing dot). Changing `$ORIGIN` forces zone replacement.",
				Computed:            true,
			},
			"content": schema.StringAttribute{
				MarkdownDescription: "BIND zonefile describing all records of the zone. Must contain an `$ORIGIN` directive.",
				CustomType:          zonetext.ZonefileType{},
				Required:            true,
			},
			"labels": schema.MapAttribute{
				MarkdownDescription: "Hetzner labels for the zone.",
				ElementType:         types.StringType,
				Optional:            true,
			},
			"delete_protection": schema.BoolAttribute{
				MarkdownDescription: "Prevent the zone from being deleted. Must be `false` before `terraform destroy` can succeed.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"authoritative_nameservers": schema.ListAttribute{
				MarkdownDescription: "Hetzner nameservers assigned to the zone, for delegation.",
				ElementType:         types.StringType,
				Computed:            true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

// ModifyPlan derives the planned zone name from $ORIGIN and requires
// replacement when it changes.
func (r *Resource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return // destroy plan
	}

	var content zonetext.ZonefileValue
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("content"), &content)...)
	if resp.Diagnostics.HasError() || content.IsNull() || content.IsUnknown() {
		return // name stays unknown until content is known
	}

	name, err := zonetext.Origin(content.ValueString())
	if err != nil {
		return // ValidateAttribute reports this with proper context
	}

	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("name"), name)...)

	if req.State.Raw.IsNull() {
		return // create: nothing to replace
	}
	var stateName types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("name"), &stateName)...)
	if !stateName.IsNull() && stateName.ValueString() != name {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("name"))
	}
}

func (r *Resource) Create(_ context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	resp.Diagnostics.AddError("Not implemented", "Create is implemented in a later task.")
}

func (r *Resource) Read(_ context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	resp.Diagnostics.AddError("Not implemented", "Read is implemented in a later task.")
}

func (r *Resource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Not implemented", "Update is implemented in a later task.")
}

func (r *Resource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddError("Not implemented", "Delete is implemented in a later task.")
}

func (r *Resource) ImportState(_ context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.AddError("Not implemented", "ImportState is implemented in a later task.")
}
```

- [x] **Step 5: Register the resource in the provider**

In `internal/provider/provider.go`, add the import `"github.com/felixhummel/terraform-provider-hetznerzone/internal/zonefile"` and replace the `Resources` method:

```go
func (p *ZoneProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		zonefile.NewResource,
	}
}
```

- [x] **Step 6: Run tests and build**

```bash
go test ./... -count=1
go build ./...
```

Expected: PASS (`TestSchema`, `TestMetadataName`, plus all earlier tests), build succeeds.

- [x] **Step 7: Commit**

```bash
git add internal/zonefile/ internal/provider/provider.go
git commit -m "feat: hetznerzone_file schema, model, and replace-on-origin-change plan logic

Co-Authored-By: Claude Fable 5 <noreply@anthropic.com>"
```

---

### Task 6: CRUD and import

**Files:**
- Modify: `internal/zonefile/resource.go` (replace the five stub methods)

**Interfaces:**
- Consumes: `model.applyZone`, `model.labelMap` (Task 5); `zonetext.Equal`, `zonetext.NewZonefileValue` (Tasks 3–4); hcloud-go: `Zone.Create/GetByID/Get/Update/Delete/ExportZonefile/ImportZonefile/ChangeProtection`, `Action.WaitFor`, `hcloud.Ptr`.
- Produces: fully functional resource; acceptance tests in Task 7 exercise it.

There are no unit tests for this task — every path talks to the API. Verification is compile + vet here, behavior is proven by Task 7's acceptance tests.

- [x] **Step 1: Implement Create**

Replace the `Create` stub in `internal/zonefile/resource.go`:

```go
func (r *Resource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	labels, diags := plan.labelMap(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// ModifyPlan derived the name from $ORIGIN; the zonefile is imported as
	// part of zone creation. If a step after Create fails, the zone exists
	// but is not in state — `terraform import <name>` recovers.
	result, _, err := r.client.Zone.Create(ctx, hcloud.ZoneCreateOpts{
		Name:     plan.Name.ValueString(),
		Mode:     hcloud.ZoneModePrimary,
		Labels:   labels,
		Zonefile: plan.Content.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Creating zone", err.Error())
		return
	}

	if result.Action != nil {
		if err := r.client.Action.WaitFor(ctx, result.Action); err != nil {
			resp.Diagnostics.AddError("Waiting for zone creation", err.Error())
			return
		}
	}

	if plan.DeleteProtection.ValueBool() {
		action, _, err := r.client.Zone.ChangeProtection(ctx, result.Zone, hcloud.ZoneChangeProtectionOpts{
			Delete: hcloud.Ptr(true),
		})
		if err != nil {
			resp.Diagnostics.AddError("Enabling delete protection", err.Error())
			return
		}
		if err := r.client.Action.WaitFor(ctx, action); err != nil {
			resp.Diagnostics.AddError("Waiting for delete protection", err.Error())
			return
		}
	}

	zone, _, err := r.client.Zone.GetByID(ctx, result.Zone.ID)
	if err != nil {
		resp.Diagnostics.AddError("Reading back created zone", err.Error())
		return
	}
	if zone == nil {
		resp.Diagnostics.AddError("Reading back created zone", "zone disappeared after creation")
		return
	}

	resp.Diagnostics.Append(plan.applyZone(ctx, zone)...)
	// plan.Content stays exactly as configured: user formatting is the state.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}
```

- [x] **Step 2: Implement Read**

```go
func (r *Resource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	zone, _, err := r.client.Zone.GetByID(ctx, state.ID.ValueInt64())
	if err != nil {
		resp.Diagnostics.AddError("Reading zone", err.Error())
		return
	}
	if zone == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	export, _, err := r.client.Zone.ExportZonefile(ctx, zone)
	if err != nil {
		resp.Diagnostics.AddError("Exporting zonefile", err.Error())
		return
	}

	if state.Content.IsNull() {
		// terraform import: no prior content, adopt the export.
		state.Content = zonetext.NewZonefileValue(export.Zonefile)
	} else {
		equal, err := zonetext.Equal(state.Content.ValueString(), export.Zonefile, zone.Name)
		if err != nil || !equal {
			// Real drift (or content we can no longer parse): adopt the
			// export so the plan shows a diff against the configuration.
			state.Content = zonetext.NewZonefileValue(export.Zonefile)
		}
	}

	resp.Diagnostics.Append(state.applyZone(ctx, zone)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
```

- [x] **Step 3: Implement Update**

```go
func (r *Resource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	zone := &hcloud.Zone{ID: state.ID.ValueInt64()}

	// Semantic equality already filtered formatting-only changes during
	// planning: a differing planned value means the records really changed.
	if plan.Content.ValueString() != state.Content.ValueString() {
		action, _, err := r.client.Zone.ImportZonefile(ctx, zone, hcloud.ZoneImportZonefileOpts{
			Zonefile: plan.Content.ValueString(),
		})
		if err != nil {
			resp.Diagnostics.AddError("Importing zonefile", err.Error())
			return
		}
		if err := r.client.Action.WaitFor(ctx, action); err != nil {
			resp.Diagnostics.AddError("Waiting for zonefile import", err.Error())
			return
		}
	}

	if !plan.Labels.Equal(state.Labels) {
		labels, diags := plan.labelMap(ctx)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		if _, _, err := r.client.Zone.Update(ctx, zone, hcloud.ZoneUpdateOpts{Labels: labels}); err != nil {
			resp.Diagnostics.AddError("Updating zone labels", err.Error())
			return
		}
	}

	if !plan.DeleteProtection.Equal(state.DeleteProtection) {
		action, _, err := r.client.Zone.ChangeProtection(ctx, zone, hcloud.ZoneChangeProtectionOpts{
			Delete: hcloud.Ptr(plan.DeleteProtection.ValueBool()),
		})
		if err != nil {
			resp.Diagnostics.AddError("Changing delete protection", err.Error())
			return
		}
		if err := r.client.Action.WaitFor(ctx, action); err != nil {
			resp.Diagnostics.AddError("Waiting for delete protection change", err.Error())
			return
		}
	}

	full, _, err := r.client.Zone.GetByID(ctx, zone.ID)
	if err != nil {
		resp.Diagnostics.AddError("Reading back updated zone", err.Error())
		return
	}
	if full == nil {
		resp.Diagnostics.AddError("Reading back updated zone", "zone disappeared during update")
		return
	}

	resp.Diagnostics.Append(plan.applyZone(ctx, full)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}
```

- [x] **Step 4: Implement Delete and ImportState**

```go
func (r *Resource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, _, err := r.client.Zone.Delete(ctx, &hcloud.Zone{ID: state.ID.ValueInt64()})
	if err != nil {
		resp.Diagnostics.AddError(
			"Deleting zone",
			"If delete protection is enabled, set delete_protection = false and apply first. API error: "+err.Error(),
		)
		return
	}
	if result.Action != nil {
		if err := r.client.Action.WaitFor(ctx, result.Action); err != nil {
			resp.Diagnostics.AddError("Waiting for zone deletion", err.Error())
			return
		}
	}
}

// ImportState accepts a zone ID or a zone name. It seeds id and name; the
// framework then calls Read, which fills everything else including content.
func (r *Resource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	zone, _, err := r.client.Zone.Get(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Importing zone", err.Error())
		return
	}
	if zone == nil {
		resp.Diagnostics.AddError("Importing zone", fmt.Sprintf("zone %q not found", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), zone.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), zone.Name)...)
}
```

- [x] **Step 5: Build, vet, test**

```bash
go build ./... && go vet ./... && go test ./... -count=1
```

Expected: build and vet clean; all existing tests still PASS.

- [x] **Step 6: Commit**

```bash
git add internal/zonefile/resource.go
git commit -m "feat: implement zone CRUD, drift detection, and import

Co-Authored-By: Claude Fable 5 <noreply@anthropic.com>"
```

---

### Task 7: API probe and acceptance tests

**Files:**
- Create: `tools/probe/main.go`
- Test: `internal/zonefile/resource_test.go`
- Possibly modify: `internal/zonetext/compare.go` + `internal/zonetext/compare_test.go` (only per the decision matrix below)

**Interfaces:**
- Consumes: everything built so far; `provider.New` for the test factory.
- Produces: verified comparison policy; passing acceptance suite.

**Requires `HCLOUD_TOKEN`.** If no token is available at execution time, write the code, verify it compiles, mark the probe/acceptance steps as blocked in the plan file, and continue — but the task is then NOT complete and must be finished when a token exists.

- [x] **Step 1: Write the probe**

`tools/probe/main.go`:

```go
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

	name := fmt.Sprintf("tf-probe-%06d.example", rand.IntN(1000000))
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
```

- [x] **Step 2: Run the probe and record findings**

> **Probe findings 2026-07-17** (zone `tf-probe-843614.de`):
> 1. SOA: only the serial changed (2022051906 → 2026071700); all other fields preserved → no change, serial-zeroing suffices.
> 2. Apex NS: exactly the imported three records exported back, nothing injected/removed → no change.
> 3. `$ORIGIN` present in the export → fallback stays informational.
> 4. `.example` rejected AND subdomain zones (`x.felixhummel-acctest.de`) rejected, both with "unsupported tld"; two-label registrable domains (`tf-probe-843614.de`) accepted → probe and `testZoneName` switched to `%06d.de` patterns.

Run: `HCLOUD_TOKEN=... go run ./tools/probe`
Expected: both zonefiles printed, zone deleted afterwards.

Record the four answers as a comment in this plan file (edit it), then apply the decision matrix:

**Decision matrix — apply only what the probe shows:**

*Finding 1 — Hetzner rewrites SOA fields beyond the serial:* in `Canonical` (`internal/zonetext/compare.go`), replace the serial-zeroing with skipping SOA records entirely:

```go
	for rr, ok := zp.Next(); ok; rr, ok = zp.Next() {
		if _, isSOA := rr.(*dns.SOA); isSOA {
			continue // Hetzner owns the SOA record; never compare it
		}
		lines = append(lines, canonicalString(rr))
	}
```

Update `compare_test.go`: the "formatting and SOA serial differences are equal" case then also passes with entirely different SOA fields; add a case proving a changed SOA is ignored. Document in the schema's `content` description: "The SOA record is managed by Hetzner and excluded from comparison."

*Finding 2 — Hetzner injects/normalizes apex NS records:* in `Canonical`, skip NS records at the apex:

```go
		if ns, isNS := rr.(*dns.NS); isNS && strings.EqualFold(ns.Hdr.Name, dns.Fqdn(origin)) {
			continue // Hetzner assigns the apex NS set; never compare it
		}
```

Add a compare_test case (apex NS present vs absent → equal; non-apex NS still compared). Document in the schema description.

*Finding 3 — export lacks `$ORIGIN`:* no code change (fallbackOrigin already handles it); note the finding in the plan file.

*Finding 4 — `.example` zone names rejected:* change `testZoneName` (Step 3) and the probe to a pattern the API accepts, e.g. `tf-acc-%06d.felixhummel-acctest.de`; note what worked.

- [x] **Step 3: Write the acceptance tests**

`internal/zonefile/resource_test.go`:

```go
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
	return fmt.Sprintf("tf-acc-%06d.example", rand.IntN(1000000))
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
```

- [x] **Step 4: Compile the tests without running them**

Run: `go vet ./... && go test ./internal/zonefile -run TestAccNothing -count=1`
Expected: compiles cleanly, no tests run (acceptance tests skip without `TF_ACC`).

- [x] **Step 5: Run the acceptance suite**

> **Result 2026-07-17:** all three `TestAccZoneFile_*` tests PASS. The `PlanOnly` reformat step initially failed — not because of comparison policy (`zonetext.Equal` returned true for the exact pair), but because terraform-plugin-framework applies `StringSemanticEquals` only to Read/Create/Update responses, never during `PlanResourceChange`. Fix: `internal/zonefile/planmodifier.go` adds a `semanticEquals` plan modifier on `content` that keeps the prior state text when `zonetext.Equal` matches — comparison policy stays in zonetext, per the closing notes.

Run: `HCLOUD_TOKEN=... make testacc`
Expected: all three `TestAccZoneFile_*` tests PASS. The `PlanOnly` reformat step is the critical one — if it fails with a non-empty plan, the comparison policy needs the decision-matrix adjustments from Step 2.

- [x] **Step 6: Commit**

```bash
git add tools/probe/ internal/zonefile/resource_test.go internal/zonetext/ docs/superpowers/plans/
git commit -m "test: API probe and acceptance suite for zone lifecycle, drift, replacement

Co-Authored-By: Claude Fable 5 <noreply@anthropic.com>"
```

---

### Task 8: Examples, docs, README, release packaging

**Files:**
- Create: `examples/provider/provider.tf`
- Create: `examples/resources/hetznerzone_file/resource.tf`
- Create: `examples/resources/hetznerzone_file/import.sh`
- Create: `.goreleaser.yml`
- Create: `terraform-registry-manifest.json`
- Modify: `README.md` (full rewrite — old naming is superseded)
- Create: `docs/index.md`, `docs/resources/file.md` (generated)

**Interfaces:**
- Consumes: the finished provider.
- Produces: registry-ready repo; `make docs` regenerates documentation.

- [x] **Step 1: Write the example configs**

`examples/provider/provider.tf`:

```hcl
terraform {
  required_providers {
    hetznerzone = {
      source = "felixhummel/hetznerzone"
    }
  }
}

# Token from the HCLOUD_TOKEN environment variable, or set token = "...".
provider "hetznerzone" {}
```

`examples/resources/hetznerzone_file/resource.tf`:

```hcl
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
```

`examples/resources/hetznerzone_file/import.sh`:

```bash
# Import by zone name or zone ID.
terraform import hetznerzone_file.example example.com
```

- [x] **Step 2: Rewrite README.md**

Replace the whole file with:

````markdown
# Terraform Provider for Hetzner Zonefiles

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
````

- [x] **Step 3: Release packaging**

`terraform-registry-manifest.json`:

```json
{
  "version": 1,
  "metadata": {
    "protocol_versions": ["6.0"]
  }
}
```

`.goreleaser.yml`:

```yaml
version: 2
project_name: terraform-provider-hetznerzone
before:
  hooks:
    - go mod tidy
builds:
  - env:
      - CGO_ENABLED=0
    mod_timestamp: '{{ .CommitTimestamp }}'
    flags:
      - -trimpath
    ldflags:
      - '-s -w -X main.version={{.Version}}'
    goos:
      - linux
      - darwin
      - freebsd
      - windows
    goarch:
      - amd64
      - arm64
    binary: '{{ .ProjectName }}_v{{ .Version }}'
archives:
  - formats: [zip]
    name_template: '{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}'
checksum:
  extra_files:
    - glob: terraform-registry-manifest.json
      name_template: '{{ .ProjectName }}_{{ .Version }}_manifest.json'
  name_template: '{{ .ProjectName }}_{{ .Version }}_SHA256SUMS'
  algorithm: sha256
signs:
  - artifacts: checksum
    args: ['--batch', '--local-user', '{{ .Env.GPG_FINGERPRINT }}', '--output', '${signature}', '--detach-sign', '${artifact}']
release:
  extra_files:
    - glob: terraform-registry-manifest.json
      name_template: '{{ .ProjectName }}_{{ .Version }}_manifest.json'
changelog:
  disable: true
```

- [x] **Step 4: Generate registry docs**

Run: `make docs`
Expected: `docs/index.md` and `docs/resources/file.md` generated from the schema descriptions and example files (tfplugindocs downloads a terraform binary on first run; network required). `docs/superpowers/` stays untouched — if tfplugindocs complains about it, note the conflict in the spec's open item 4 and keep going.

- [x] **Step 5: Full verification**

```bash
make test && make build && go vet ./...
```

Expected: everything green.

- [x] **Step 6: Commit**

```bash
git add examples/ README.md .goreleaser.yml terraform-registry-manifest.json docs/ Makefile
git commit -m "docs: examples, registry docs, README, and release packaging

Co-Authored-By: Claude Fable 5 <noreply@anthropic.com>"
```

---

## Closing notes for the executor

- **Deferred on purpose** (spec non-goals): CI pipelines, actual registry publishing, GPG key setup, LICENSE choice, data sources, secondary zones, zone-default TTL.
- The spec's open items 1–3 are resolved by Task 7's probe + decision matrix; open item 4 (docs dir overlap) is only relevant at publish time.
- If the `PlanOnly` reformat step in Task 7 fails, the fix belongs in `internal/zonetext/compare.go` comparison policy (decision matrix), never in ad-hoc string munging in the resource.
