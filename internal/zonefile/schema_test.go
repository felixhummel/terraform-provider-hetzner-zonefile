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
