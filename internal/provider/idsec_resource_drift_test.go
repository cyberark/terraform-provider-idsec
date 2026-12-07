// Copyright CyberArk 2026
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	sdkcommon "github.com/cyberark/idsec-sdk-golang/pkg/common"
	"github.com/cyberark/idsec-sdk-golang/pkg/services"
	"github.com/cyberark/terraform-provider-idsec/internal/actions"
)

// driftTestState is the state model of the fake resource used by the drift tests.
type driftTestState struct {
	ID string `mapstructure:"id"`
}

// driftTestRequest is the input of the fake service's read action.
type driftTestRequest struct {
	ID string `mapstructure:"id"`
}

// driftTestService is a fake SDK service whose read action returns err.
// The "thing" action name resolves to the Thing method.
type driftTestService struct {
	err error
}

func (f *driftTestService) ServiceConfig() services.IdsecServiceConfig {
	return services.IdsecServiceConfig{ServiceName: "drift-test"}
}

func (f *driftTestService) AddExtraContextField(name, shortName, value string) error { return nil }

func (f *driftTestService) ClearExtraContext() error { return nil }

func (f *driftTestService) Thing(req *driftTestRequest) (*driftTestState, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &driftTestState{ID: req.ID}, nil
}

// newDriftTestResource builds an IdsecResource wired to a driftTestService returning err.
func newDriftTestResource(err error) *IdsecResource {
	serviceConfig := &services.IdsecServiceConfig{ServiceName: "drift-test"}
	actionDef := CreateTestActionDefinition("drift-test", "drift test resource")
	actionDef.SupportedOperations = []actions.IdsecServiceActionOperation{actions.ReadOperation}
	actionDef.ActionsMappings = map[actions.IdsecServiceActionOperation]string{
		actions.ReadOperation: "thing",
	}
	actionDef.Schemas = map[string]interface{}{
		"thing": &driftTestRequest{},
	}
	actionDef.StateSchema = &driftTestState{}
	return &IdsecResource{
		IdsecServiceHelper: IdsecServiceHelper{
			serviceConfig: serviceConfig,
			service:       &driftTestService{err: err},
		},
		serviceConfig:    serviceConfig,
		actionDefinition: actionDef,
	}
}

// newDriftTestState returns a state holding a resource with the given id.
func newDriftTestState(id string) tfsdk.State {
	return tfsdk.State{
		Schema: schema.Schema{
			Attributes: map[string]schema.Attribute{
				"id": schema.StringAttribute{Computed: true},
			},
		},
		Raw: tftypes.NewValue(
			tftypes.Object{AttributeTypes: map[string]tftypes.Type{"id": tftypes.String}},
			map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, id)},
		),
	}
}

// TestIdsecResource_triggerOperation_readNotFoundDrift verifies that a Read whose SDK error
// wraps sdkcommon.ErrNotFound (a resource deleted outside Terraform) removes the resource from
// state without an error, so the next plan recreates it. Any other error must still fail the
// Read and keep the state, so a transient failure can never drop a live resource.
func TestIdsecResource_triggerOperation_readNotFoundDrift(t *testing.T) {
	notFoundErr := fmt.Errorf("policy [res-1] not found - [404] - [UAP1001]: %w", sdkcommon.ErrNotFound)
	plainErr := errors.New("failed to retrieve policy - [500] - [internal error]")

	tests := []struct {
		name        string
		serviceErr  error
		wantError   bool
		wantRemoved bool
	}{
		{
			name:        "not_found_removes_resource",
			serviceErr:  notFoundErr,
			wantError:   false,
			wantRemoved: true,
		},
		{
			name:        "other_error_fails_and_keeps_state",
			serviceErr:  plainErr,
			wantError:   true,
			wantRemoved: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			res := newDriftTestResource(tt.serviceErr)
			state := newDriftTestState("res-1")
			respState := newDriftTestState("res-1")

			var diagnostics diag.Diagnostics
			res.triggerOperation(ctx, actions.ReadOperation, &diagnostics, nil, &state, nil, &respState, nil, nil)

			if got := diagnostics.HasError(); got != tt.wantError {
				t.Fatalf("diagnostics.HasError() = %v, want %v; diagnostics: %v", got, tt.wantError, diagnostics)
			}
			if got := respState.Raw.IsNull(); got != tt.wantRemoved {
				t.Fatalf("resource removed from state = %v, want %v", got, tt.wantRemoved)
			}
		})
	}
}
