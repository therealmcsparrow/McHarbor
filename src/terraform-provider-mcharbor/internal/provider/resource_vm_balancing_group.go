// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// vmBalancingGroupsPath is where the KVM plugin mounts its balancing groups. The generated client
// is built from the host's OpenAPI document, which does not describe plugin routes, so this
// resource calls the plugin's declared route through the same authenticated HTTP client.
const vmBalancingGroupsPath = "/api/vm-balancing/groups"

// vmBalancingPermissions are the keys the plugin's group routes enforce, named in a 403.
var vmBalancingPermissions = map[string][]string{
	"vmBalancingGroupRead":   {"compute.balance.view"},
	"vmBalancingGroupWrite":  {"compute.balance.manage"},
	"vmBalancingGroupDelete": {"compute.balance.manage"},
}

type vmBalancingGroupResource struct{ c *apiClient }

type vmBalancingGroupModel struct {
	ID                 types.String  `tfsdk:"id"`
	Name               types.String  `tfsdk:"name"`
	EnvironmentIDs     types.Set     `tfsdk:"environment_ids"`
	Mode               types.String  `tfsdk:"mode"`
	WindowCron         types.String  `tfsdk:"window_cron"`
	Enabled            types.Bool    `tfsdk:"enabled"`
	ImbalanceThreshold types.Float64 `tfsdk:"imbalance_threshold"`
	MaxMoves           types.Int64   `tfsdk:"max_moves"`
	CPUWeightPercent   types.Int64   `tfsdk:"cpu_weight_percent"`
	RequireApproval    types.Bool    `tfsdk:"require_approval"`
}

// vmBalancingGroupWire is the plugin's JSON for a group, in both directions.
type vmBalancingGroupWire struct {
	ID                 string   `json:"id,omitempty"`
	Name               string   `json:"name"`
	EnvironmentIDs     []string `json:"environmentIds"`
	Mode               string   `json:"mode"`
	WindowCron         string   `json:"windowCron"`
	Enabled            bool     `json:"enabled"`
	ImbalanceThreshold float64  `json:"imbalanceThreshold"`
	MaxMoves           int      `json:"maxMoves"`
	CPUWeightPct       int      `json:"cpuWeightPct"`
	RequireApproval    bool     `json:"requireApproval"`
}

var (
	_ resource.ResourceWithConfigure   = &vmBalancingGroupResource{}
	_ resource.ResourceWithImportState = &vmBalancingGroupResource{}
)

func newVMBalancingGroupResource() resource.Resource { return &vmBalancingGroupResource{} }

func (r *vmBalancingGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_balancing_group"
}

func (r *vmBalancingGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A VM balancing group of the KVM plugin: hosts balanced together, how McHarbor may act on its " +
			"recommendations, and when it may act alone. Requires the KVM plugin to be installed. Needs " +
			"compute.balance.view to read and compute.balance.manage to create, change and remove. Pools and " +
			"bridge maps are not managed here and are kept as stored.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"name": schema.StringAttribute{Required: true},
			"environment_ids": schema.SetAttribute{
				Required: true, ElementType: types.StringType,
				Description: "The hosts (environment ids) balanced together; two or more.",
			},
			"mode": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("recommend"),
				Validators:  []validator.String{oneOf("recommend", "approval", "automatic")},
				Description: "recommend, approval or automatic.",
			},
			"window_cron": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString(""),
				Description: "Cron expression of the automatic window; required for the automatic mode.",
			},
			"enabled": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
			"imbalance_threshold": schema.Float64Attribute{
				Optional: true, Computed: true, Default: float64default.StaticFloat64(10),
				Description: "Imbalance score below which nothing moves (1-100).",
			},
			"max_moves": schema.Int64Attribute{
				Optional: true, Computed: true, Default: int64default.StaticInt64(3),
				Description: "Most guests one run moves (1-50).",
			},
			"cpu_weight_percent": schema.Int64Attribute{
				Optional: true, Computed: true, Default: int64default.StaticInt64(50),
				Description: "Share of the load score that comes from processor use (0-100).",
			},
			"require_approval": schema.BoolAttribute{
				Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				Description: "Hold every apply and automatic run in the approvals queue until someone else approves it.",
			},
		},
	}
}

func (r *vmBalancingGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*apiClient); ok {
		r.c = c
	}
}

// pluginCall sends one request to a plugin-mounted route with the provider's credentials and
// returns it in the shape decode reads.
func pluginCall(ctx context.Context, c *apiClient, method, path string, body any) call {
	reader := bytes.NewReader(nil)
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return call{err: err}
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.api.Server, "/")+path, reader)
	if err != nil {
		return call{err: err}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, edit := range c.api.RequestEditors {
		if err := edit(ctx, req); err != nil {
			return call{err: err}
		}
	}
	resp, err := c.api.Client.Do(req)
	return call{resp: resp, err: err}
}

// decodePlugin is decode for a plugin route, naming the permission a 403 needs since the
// generated permission table does not know plugin operations.
func decodePlugin(c call, operation string, out any) error {
	err := decode(c, operation, out)
	var apiErr *APIError
	if errors.As(err, &apiErr) && len(apiErr.Permissions) == 0 {
		apiErr.Permissions = vmBalancingPermissions[operation]
	}
	return err
}

func (m vmBalancingGroupModel) wire(ids []string) vmBalancingGroupWire {
	return vmBalancingGroupWire{
		Name: m.Name.ValueString(), EnvironmentIDs: ids, Mode: m.Mode.ValueString(), WindowCron: m.WindowCron.ValueString(),
		Enabled: m.Enabled.ValueBool(), ImbalanceThreshold: m.ImbalanceThreshold.ValueFloat64(),
		MaxMoves: int(m.MaxMoves.ValueInt64()), CPUWeightPct: int(m.CPUWeightPercent.ValueInt64()),
		RequireApproval: m.RequireApproval.ValueBool(),
	}
}

func vmBalancingGroupFromAPI(w vmBalancingGroupWire) vmBalancingGroupModel {
	return vmBalancingGroupModel{
		ID: types.StringValue(w.ID), Name: types.StringValue(w.Name), EnvironmentIDs: stringSet(w.EnvironmentIDs),
		Mode: types.StringValue(w.Mode), WindowCron: types.StringValue(w.WindowCron), Enabled: types.BoolValue(w.Enabled),
		ImbalanceThreshold: types.Float64Value(w.ImbalanceThreshold), MaxMoves: types.Int64Value(int64(w.MaxMoves)),
		CPUWeightPercent: types.Int64Value(int64(w.CPUWeightPct)), RequireApproval: types.BoolValue(w.RequireApproval),
	}
}

func (r *vmBalancingGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vmBalancingGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := plan.wire(setStrings(ctx, plan.EnvironmentIDs, &resp.Diagnostics))
	var got vmBalancingGroupWire
	if err := decodePlugin(pluginCall(ctx, r.c, http.MethodPost, vmBalancingGroupsPath, body), "vmBalancingGroupWrite", &got); err != nil {
		addError(&resp.Diagnostics, "Creating VM balancing group", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, vmBalancingGroupFromAPI(got))...)
}

func (r *vmBalancingGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state vmBalancingGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var got vmBalancingGroupWire
	if err := decodePlugin(pluginCall(ctx, r.c, http.MethodGet, vmBalancingGroupsPath+"/"+state.ID.ValueString(), nil), "vmBalancingGroupRead", &got); err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		addError(&resp.Diagnostics, "Reading VM balancing group", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, vmBalancingGroupFromAPI(got))...)
}

func (r *vmBalancingGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state vmBalancingGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := plan.wire(setStrings(ctx, plan.EnvironmentIDs, &resp.Diagnostics))
	var got vmBalancingGroupWire
	if err := decodePlugin(pluginCall(ctx, r.c, http.MethodPut, vmBalancingGroupsPath+"/"+state.ID.ValueString(), body), "vmBalancingGroupWrite", &got); err != nil {
		addError(&resp.Diagnostics, "Updating VM balancing group", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, vmBalancingGroupFromAPI(got))...)
}

func (r *vmBalancingGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state vmBalancingGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := decodePlugin(pluginCall(ctx, r.c, http.MethodDelete, vmBalancingGroupsPath+"/"+state.ID.ValueString(), nil), "vmBalancingGroupDelete", nil); err != nil && !isNotFound(err) {
		addError(&resp.Diagnostics, "Deleting VM balancing group", err)
	}
}

func (r *vmBalancingGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
