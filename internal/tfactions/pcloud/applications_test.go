// Copyright CyberArk 2026
// SPDX-License-Identifier: Apache-2.0

package pcloud

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/cyberark/idsec-sdk-golang/pkg/services/pcloud/applications/actions"
	applicationsmodels "github.com/cyberark/idsec-sdk-golang/pkg/services/pcloud/applications/models"
	tfactions "github.com/cyberark/terraform-provider-idsec/internal/actions"
	"github.com/cyberark/terraform-provider-idsec/internal/schemas"
)

// DVP-12378: pCloud returns the unset Subject, Issuer and SubjectAlternativeName of a certificateattr
// auth method as empty strings, and the SDK now parses them to empty lists. A SAN-only resource must
// still end up with null Subject and Issuer in state, otherwise the second plan shows drift against a
// configuration that leaves them out.

func authMethodResource(t *testing.T) (*tfactions.IdsecServiceTerraformResourceActionDefinition, schema.Schema) {
	t.Helper()
	for _, cfg := range tfactions.AllTerraformConfigs() {
		if cfg.ServiceName != "pcloud-applications" {
			continue
		}
		for _, res := range cfg.Resources {
			if res.ActionName != "pcloud-application-auth-method" {
				continue
			}
			createModel := actions.ActionToSchemaMap[res.ActionsMappings[tfactions.CreateOperation]]
			updateModel := actions.ActionToSchemaMap[res.ActionsMappings[tfactions.UpdateOperation]]
			s, diags := schemas.GenerateResourceSchemaFromStruct(createModel, updateModel, res.StateSchema, nil,
				res.ExtraRequiredAttributes, nil, nil, nil, res.ComputedAttributes, nil, nil, nil)
			if diags.HasError() {
				t.Fatalf("schema generation failed: %v", diags)
			}
			return res, s
		}
	}
	t.Fatal("pcloud-application-auth-method resource is not registered")
	return nil, schema.Schema{}
}

func certKeyVals(key, value string) []applicationsmodels.IdsecPCloudApplicationAuthMethodCertKeyVal {
	return []applicationsmodels.IdsecPCloudApplicationAuthMethodCertKeyVal{{Key: key, Value: value}}
}

// nullPlan builds a plan in which every attribute is null except the ones set in values.
func nullPlan(t *testing.T, ctx context.Context, s schema.Schema, values map[string]tftypes.Value) tfsdk.Plan {
	t.Helper()
	objType, ok := s.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatalf("schema type is not an object: %v", s.Type().TerraformType(ctx))
	}
	raw := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, attrType := range objType.AttributeTypes {
		raw[name] = tftypes.NewValue(attrType, nil)
	}
	for name, value := range values {
		raw[name] = value
	}
	return tfsdk.Plan{Raw: tftypes.NewValue(objType, raw), Schema: s}
}

func TestAuthMethodSingleCertificateAttributeState(t *testing.T) {
	ctx := context.Background()
	res, s := authMethodResource(t)
	schemaAttrs := schemas.ResourceSchemaToSchemaAttrTypes(s)
	if res.StateSchema == nil {
		t.Fatal("state schema is missing")
	}

	subjectType, ok := s.Attributes["subject"].GetType().TerraformType(ctx).(tftypes.List)
	if !ok {
		t.Fatalf("subject is not a list: %v", s.Attributes["subject"].GetType().TerraformType(ctx))
	}
	attrList := func(key, value string) tftypes.Value {
		elemType := subjectType.ElementType
		return tftypes.NewValue(tftypes.List{ElementType: elemType}, []tftypes.Value{
			tftypes.NewValue(elemType, map[string]tftypes.Value{
				"key":   tftypes.NewValue(tftypes.String, key),
				"value": tftypes.NewValue(tftypes.String, value),
			}),
		})
	}

	tests := []struct {
		name      string
		result    *applicationsmodels.IdsecPCloudApplicationAuthMethod
		planned   map[string]tftypes.Value
		populated string
		nullAttrs []string
	}{
		{
			name: "san_only",
			result: &applicationsmodels.IdsecPCloudApplicationAuthMethod{
				AppID: "app", AuthID: "1", AuthType: applicationsmodels.ApplicationAuthMethodCertificateAttr,
				Subject: []applicationsmodels.IdsecPCloudApplicationAuthMethodCertKeyVal{}, Issuer: nil,
				SubjectAlternativeName: certKeyVals("DNS Name", "host.example.com"),
			},
			planned:   map[string]tftypes.Value{"subject_alternative_name": attrList("DNS Name", "host.example.com")},
			populated: "subject_alternative_name",
			nullAttrs: []string{"subject", "issuer"},
		},
		{
			name: "subject_only",
			result: &applicationsmodels.IdsecPCloudApplicationAuthMethod{
				AppID: "app", AuthID: "2", AuthType: applicationsmodels.ApplicationAuthMethodCertificateAttr,
				Subject: certKeyVals("CN", "myapp"),
				Issuer:  []applicationsmodels.IdsecPCloudApplicationAuthMethodCertKeyVal{},
			},
			planned:   map[string]tftypes.Value{"subject": attrList("CN", "myapp")},
			populated: "subject",
			nullAttrs: []string{"issuer", "subject_alternative_name"},
		},
		{
			name: "issuer_only",
			result: &applicationsmodels.IdsecPCloudApplicationAuthMethod{
				AppID: "app", AuthID: "3", AuthType: applicationsmodels.ApplicationAuthMethodCertificateAttr,
				Issuer:                 certKeyVals("CN", "Test CA"),
				SubjectAlternativeName: []applicationsmodels.IdsecPCloudApplicationAuthMethodCertKeyVal{},
			},
			planned:   map[string]tftypes.Value{"issuer": attrList("CN", "Test CA")},
			populated: "issuer",
			nullAttrs: []string{"subject", "subject_alternative_name"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			planned := tt.planned
			planned["app_id"] = tftypes.NewValue(tftypes.String, "app")
			planned["auth_type"] = tftypes.NewValue(tftypes.String, applicationsmodels.ApplicationAuthMethodCertificateAttr)
			plan := nullPlan(t, ctx, s, planned)

			stateObj, err := schemas.StructToStateObject(ctx, tt.result, nil, &plan, schemaAttrs)
			if err != nil {
				t.Fatalf("StructToStateObject failed: %v", err)
			}
			merged, err := schemas.MergePlanToStateObject(ctx, &plan, stateObj, schemaAttrs)
			if err != nil {
				t.Fatalf("MergePlanToStateObject failed: %v", err)
			}

			attrs := merged.Attributes()
			list, ok := attrs[tt.populated].(types.List)
			if !ok || list.IsNull() || len(list.Elements()) != 1 {
				t.Errorf("%s should hold exactly one element, got %v", tt.populated, attrs[tt.populated])
			}
			for _, name := range tt.nullAttrs {
				if !attrs[name].IsNull() {
					t.Errorf("%s should be null to match the config, got %v", name, attrs[name])
				}
			}
			if id, ok := attrs["auth_id"].(types.String); !ok || id.ValueString() != tt.result.AuthID {
				t.Errorf("auth_id should be %q, got %v", tt.result.AuthID, attrs["auth_id"])
			}
		})
	}
}

// Guards the premise of the test above: a nil and an empty SDK slice must convert to the same value.
func TestAuthMethodNilAndEmptyCertificateListsConvertAlike(t *testing.T) {
	ctx := context.Background()
	_, s := authMethodResource(t)
	schemaAttrs := schemas.ResourceSchemaToSchemaAttrTypes(s)

	convert := func(list []applicationsmodels.IdsecPCloudApplicationAuthMethodCertKeyVal) attr.Value {
		result := &applicationsmodels.IdsecPCloudApplicationAuthMethod{
			AppID: "app", AuthID: "1", AuthType: applicationsmodels.ApplicationAuthMethodCertificateAttr, Subject: list,
		}
		obj, err := schemas.StructToStateObject(ctx, result, nil, nil, schemaAttrs)
		if err != nil {
			t.Fatalf("StructToStateObject failed: %v", err)
		}
		return obj.Attributes()["subject"]
	}

	nilValue := convert(nil)
	emptyValue := convert([]applicationsmodels.IdsecPCloudApplicationAuthMethodCertKeyVal{})
	if !nilValue.Equal(emptyValue) {
		t.Errorf("nil and empty lists convert differently: %v vs %v", nilValue, emptyValue)
	}
}
