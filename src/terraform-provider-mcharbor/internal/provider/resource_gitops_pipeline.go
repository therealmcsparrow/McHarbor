// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package provider

import (
	"context"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/therealmcsparrow/terraform-provider-mcharbor/internal/client"
)

type gitopsPipelineResource struct{ c *apiClient }

type gitopsPipelineStageModel struct {
	StageName           types.String `tfsdk:"stage_name"`
	TargetEnvironmentID types.String `tfsdk:"target_environment_id"`
	DeployMode          types.String `tfsdk:"deploy_mode"`
	Branch              types.String `tfsdk:"branch"`
	ComposePath         types.String `tfsdk:"compose_path"`
	RequiresApproval    types.Bool   `tfsdk:"requires_approval"`
}

type gitopsPipelineModel struct {
	ID                      types.String               `tfsdk:"id"`
	Name                    types.String               `tfsdk:"name"`
	Description             types.String               `tfsdk:"description"`
	RepoID                  types.String               `tfsdk:"repo_id"`
	TriggerType             types.String               `tfsdk:"trigger_type"`
	Enabled                 types.Bool                 `tfsdk:"enabled"`
	Stages                  []gitopsPipelineStageModel `tfsdk:"stages"`
	PreviewTTLHours         types.Int64                `tfsdk:"preview_ttl_hours"`
	PreviewMaxConcurrent    types.Int64                `tfsdk:"preview_max_concurrent"`
	PreviewHostnameTemplate types.String               `tfsdk:"preview_hostname_template"`
	PreviewBaseDomain       types.String               `tfsdk:"preview_base_domain"`
	PreviewOwnerUserID      types.String               `tfsdk:"preview_owner_user_id"`
	PreviewCommentEnabled   types.Bool                 `tfsdk:"preview_comment_enabled"`
}

// gitopsPipelineAPI is the pipeline as the server returns it; the generated
// client does not type this response body.
type gitopsPipelineAPI struct {
	ID                      string `json:"id"`
	Name                    string `json:"name"`
	RepoID                  string `json:"repoId"`
	Description             string `json:"description"`
	Enabled                 bool   `json:"enabled"`
	TriggerType             string `json:"triggerType"`
	PreviewTTLHours         int    `json:"previewTtlHours"`
	PreviewMaxConcurrent    int    `json:"previewMaxConcurrent"`
	PreviewHostnameTemplate string `json:"previewHostnameTemplate"`
	PreviewBaseDomain       string `json:"previewBaseDomain"`
	PreviewOwnerUserID      string `json:"previewOwnerUserId"`
	PreviewCommentEnabled   bool   `json:"previewCommentEnabled"`
	Stages                  []struct {
		StageName           string `json:"stageName"`
		StageIndex          int    `json:"stageIndex"`
		TargetEnvironmentID string `json:"targetEnvironmentId"`
		DeployMode          string `json:"deployMode"`
		Branch              string `json:"branch"`
		ComposePath         string `json:"composePath"`
		RequiresApproval    bool   `json:"requiresApproval"`
	} `json:"stages"`
}

var (
	_ resource.ResourceWithConfigure   = &gitopsPipelineResource{}
	_ resource.ResourceWithImportState = &gitopsPipelineResource{}
)

func newGitopsPipelineResource() resource.Resource { return &gitopsPipelineResource{} }

func (r *gitopsPipelineResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_gitops_pipeline"
}

func (r *gitopsPipelineResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keepString := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A GitOps pipeline: the stages a repository's compose files are promoted through, and the " +
			"pull-request preview policy that applies to it. Requires gitops.view to read, gitops.manage to create and " +
			"change, and gitops.delete to remove. Preview attributes left out keep the server's defaults on create and " +
			"the stored values on update.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Computed: true, PlanModifiers: keepString},
			"name":        schema.StringAttribute{Required: true},
			"description": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("")},
			"repo_id": schema.StringAttribute{
				Required:      true,
				Description:   "The git repository the pipeline deploys from. It cannot change; a different repository replaces the pipeline.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"trigger_type": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("auto"),
				Description: "auto, manual or pr_preview.",
				Validators:  []validator.String{oneOf("auto", "manual", "pr_preview")},
			},
			"enabled": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true)},
			"stages": schema.ListNestedAttribute{
				Required:    true,
				Description: "Ordered stages; the position in the list is the stage index.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"stage_name":            schema.StringAttribute{Required: true},
					"target_environment_id": schema.StringAttribute{Required: true},
					"deploy_mode": schema.StringAttribute{
						Optional: true, Computed: true, Default: stringdefault.StaticString("auto"),
						Description: "auto, manual or pr_preview.",
						Validators:  []validator.String{oneOf("auto", "manual", "pr_preview")},
					},
					"branch":            schema.StringAttribute{Required: true},
					"compose_path":      schema.StringAttribute{Required: true},
					"requires_approval": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)},
				}},
			},
			"preview_ttl_hours": schema.Int64Attribute{
				Optional: true, Computed: true, Description: "Hours a pull-request preview lives before it is reaped.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"preview_max_concurrent": schema.Int64Attribute{
				Optional: true, Computed: true, Description: "Most previews of this pipeline alive at once; a new one beyond it is refused.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"preview_hostname_template": schema.StringAttribute{
				Optional: true, Computed: true, Description: "Template for a preview's hostname.", PlanModifiers: keepString,
			},
			"preview_base_domain": schema.StringAttribute{
				Optional: true, Computed: true, Description: "Domain a preview's hostname is placed under.", PlanModifiers: keepString,
			},
			"preview_owner_user_id": schema.StringAttribute{
				Optional: true, Computed: true, Description: "The user the preview environments are created as.", PlanModifiers: keepString,
			},
			"preview_comment_enabled": schema.BoolAttribute{
				Optional: true, Computed: true, Description: "Post the preview URL back on the pull request.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *gitopsPipelineResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*apiClient); ok {
		r.c = c
	}
}

func gitopsStagesInput(stages []gitopsPipelineStageModel) []client.GitopsStageInput {
	out := make([]client.GitopsStageInput, 0, len(stages))
	for i, s := range stages {
		out = append(out, client.GitopsStageInput{
			StageIndex:          i,
			StageName:           s.StageName.ValueString(),
			TargetEnvironmentId: s.TargetEnvironmentID.ValueString(),
			DeployMode:          s.DeployMode.ValueString(),
			Branch:              s.Branch.ValueString(),
			ComposePath:         s.ComposePath.ValueString(),
			RequiresApproval:    s.RequiresApproval.ValueBool(),
		})
	}
	return out
}

// gitopsPreviewInput sends only the preview attributes the plan sets to
// something the server does not already hold, because an omitted field keeps
// the stored value on update and takes the default on create.
func gitopsPreviewInput(plan gitopsPipelineModel, state *gitopsPipelineModel) *client.GitopsPreviewPolicyInput {
	changedStr := func(p types.String, s func(*gitopsPipelineModel) types.String) *string {
		if p.IsNull() || p.IsUnknown() || (state != nil && p.Equal(s(state))) {
			return nil
		}
		return strPtr(p)
	}
	in := &client.GitopsPreviewPolicyInput{
		HostnameTemplate: changedStr(plan.PreviewHostnameTemplate, func(m *gitopsPipelineModel) types.String { return m.PreviewHostnameTemplate }),
		BaseDomain:       changedStr(plan.PreviewBaseDomain, func(m *gitopsPipelineModel) types.String { return m.PreviewBaseDomain }),
		OwnerUserId:      changedStr(plan.PreviewOwnerUserID, func(m *gitopsPipelineModel) types.String { return m.PreviewOwnerUserID }),
	}
	if state == nil || !plan.PreviewTTLHours.Equal(state.PreviewTTLHours) {
		in.TtlHours = intPtr(plan.PreviewTTLHours)
	}
	if state == nil || !plan.PreviewMaxConcurrent.Equal(state.PreviewMaxConcurrent) {
		in.MaxConcurrent = intPtr(plan.PreviewMaxConcurrent)
	}
	if state == nil || !plan.PreviewCommentEnabled.Equal(state.PreviewCommentEnabled) {
		in.CommentEnabled = boolPtr(plan.PreviewCommentEnabled)
	}
	if *in == (client.GitopsPreviewPolicyInput{}) {
		return nil
	}
	return in
}

func (r *gitopsPipelineResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan gitopsPipelineModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := client.GitopsCreatePipelineJSONRequestBody{
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		RepoId:      plan.RepoID.ValueString(),
		TriggerType: plan.TriggerType.ValueString(),
		Stages:      gitopsStagesInput(plan.Stages),
		Preview:     gitopsPreviewInput(plan, nil),
	}
	var p gitopsPipelineAPI
	if err := decode(apiCall(r.c.api.GitopsCreatePipeline(ctx, body)), "gitopsCreatePipeline", &p); err != nil {
		addError(&resp.Diagnostics, "Creating GitOps pipeline", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, gitopsPipelineFromAPI(p))...)
	if resp.Diagnostics.HasError() || p.Enabled == plan.Enabled.ValueBool() {
		return
	}
	enabled := plan.Enabled.ValueBool()
	if err := decode(apiCall(r.c.api.GitopsUpdatePipeline(ctx, p.ID, client.GitopsUpdatePipelineJSONRequestBody{Enabled: &enabled})), "gitopsUpdatePipeline", &p); err != nil {
		addError(&resp.Diagnostics, "Setting GitOps pipeline enabled", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, gitopsPipelineFromAPI(p))...)
}

func (r *gitopsPipelineResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state gitopsPipelineModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var p gitopsPipelineAPI
	err := decode(apiCall(r.c.api.GitopsGetPipeline(ctx, state.ID.ValueString())), "gitopsGetPipeline", &p)
	if isNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		addError(&resp.Diagnostics, "Reading GitOps pipeline", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, gitopsPipelineFromAPI(p))...)
}

func (r *gitopsPipelineResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state gitopsPipelineModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	stages := gitopsStagesInput(plan.Stages)
	body := client.GitopsUpdatePipelineJSONRequestBody{
		Name:        strPtr(plan.Name),
		Description: strPtr(plan.Description),
		TriggerType: strPtr(plan.TriggerType),
		Enabled:     boolPtr(plan.Enabled),
		Stages:      &stages,
		Preview:     gitopsPreviewInput(plan, &state),
	}
	var p gitopsPipelineAPI
	if err := decode(apiCall(r.c.api.GitopsUpdatePipeline(ctx, state.ID.ValueString(), body)), "gitopsUpdatePipeline", &p); err != nil {
		addError(&resp.Diagnostics, "Updating GitOps pipeline", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, gitopsPipelineFromAPI(p))...)
}

func (r *gitopsPipelineResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state gitopsPipelineModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := decode(apiCall(r.c.api.GitopsDeletePipeline(ctx, state.ID.ValueString())), "gitopsDeletePipeline", nil)
	if err != nil && !isNotFound(err) {
		addError(&resp.Diagnostics, "Deleting GitOps pipeline", err)
	}
}

func (r *gitopsPipelineResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func gitopsPipelineFromAPI(p gitopsPipelineAPI) gitopsPipelineModel {
	sort.SliceStable(p.Stages, func(i, j int) bool { return p.Stages[i].StageIndex < p.Stages[j].StageIndex })
	stages := make([]gitopsPipelineStageModel, 0, len(p.Stages))
	for _, s := range p.Stages {
		stages = append(stages, gitopsPipelineStageModel{
			StageName:           types.StringValue(s.StageName),
			TargetEnvironmentID: types.StringValue(s.TargetEnvironmentID),
			DeployMode:          types.StringValue(s.DeployMode),
			Branch:              types.StringValue(s.Branch),
			ComposePath:         types.StringValue(s.ComposePath),
			RequiresApproval:    types.BoolValue(s.RequiresApproval),
		})
	}
	return gitopsPipelineModel{
		ID:                      types.StringValue(p.ID),
		Name:                    types.StringValue(p.Name),
		Description:             types.StringValue(p.Description),
		RepoID:                  types.StringValue(p.RepoID),
		TriggerType:             types.StringValue(p.TriggerType),
		Enabled:                 types.BoolValue(p.Enabled),
		Stages:                  stages,
		PreviewTTLHours:         types.Int64Value(int64(p.PreviewTTLHours)),
		PreviewMaxConcurrent:    types.Int64Value(int64(p.PreviewMaxConcurrent)),
		PreviewHostnameTemplate: types.StringValue(p.PreviewHostnameTemplate),
		PreviewBaseDomain:       types.StringValue(p.PreviewBaseDomain),
		PreviewOwnerUserID:      types.StringValue(p.PreviewOwnerUserID),
		PreviewCommentEnabled:   types.BoolValue(p.PreviewCommentEnabled),
	}
}
