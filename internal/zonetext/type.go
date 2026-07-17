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
