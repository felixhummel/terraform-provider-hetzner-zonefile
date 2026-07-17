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
