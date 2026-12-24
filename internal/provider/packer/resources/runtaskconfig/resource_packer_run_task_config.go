// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package runtaskconfig

import (
	"context"
	"fmt"

	packermodels "github.com/hashicorp/hcp-sdk-go/clients/cloud-packer-service/stable/2023-01-01/models"
	sharedmodels "github.com/hashicorp/hcp-sdk-go/clients/cloud-shared/v1/models"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-provider-hcp/internal/clients"
	"github.com/hashicorp/terraform-provider-hcp/internal/clients/packerv2"
	"github.com/hashicorp/terraform-provider-hcp/internal/provider/modifiers"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &resourcePackerRunTaskConfig{}
var _ resource.ResourceWithConfigure = &resourcePackerRunTaskConfig{}
var _ resource.ResourceWithModifyPlan = &resourcePackerRunTaskConfig{}

func NewPackerRunTaskConfigResource() resource.Resource {
	return &resourcePackerRunTaskConfig{}
}

type resourcePackerRunTaskConfig struct {
	client *clients.Client
}

func (r *resourcePackerRunTaskConfig) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_packer_run_task_config"
}

func (r *resourcePackerRunTaskConfig) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The Packer Run Task Config resource allows you to manage how the HCP Packer run task behaves when it validates images. " +
			"Destroying this resource does not change the configured behaviour.",

		Attributes: map[string]schema.Attribute{
			"on_untracked_image": schema.StringAttribute{
				Required:    true,
				Description: "The run task behaviour when an untracked image is detected. Valid values are `WARN` and `FAIL`.",
				Validators: []validator.String{
					stringvalidator.OneOf(
						string(packermodels.HashicorpCloudPacker20230101RunTaskBehaviourWARN),
						string(packermodels.HashicorpCloudPacker20230101RunTaskBehaviourFAIL),
					),
				},
			},

			// Optional fields
			"project_id": schema.StringAttribute{
				Description: "The ID of the project where the HCP Packer Registry is located. " +
					"If unspecified, the project the provider is configured with will be used.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},

			"organization_id": schema.StringAttribute{
				Description: "The ID of the HCP organization where the HCP Packer Registry is located.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *resourcePackerRunTaskConfig) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*clients.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client
}

func (r *resourcePackerRunTaskConfig) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	modifiers.ModifyPlanForDefaultProjectChange(ctx, r.client.Config.ProjectID, req.State, req.Config, req.Plan, resp)
}

type runTaskConfig struct {
	ProjectID        types.String `tfsdk:"project_id"`
	OrganizationID   types.String `tfsdk:"organization_id"`
	OnUntrackedImage types.String `tfsdk:"on_untracked_image"`
}

// behaviourValue returns the behaviour as a Terraform value, using UNSET if the API returned none.
func behaviourValue(behaviour *packermodels.HashicorpCloudPacker20230101RunTaskBehaviour) types.String {
	if behaviour == nil {
		return types.StringValue(string(packermodels.HashicorpCloudPacker20230101RunTaskBehaviourUNSET))
	}
	return types.StringValue(string(*behaviour))
}

func (r *resourcePackerRunTaskConfig) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan runTaskConfig

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := r.client.Config.ProjectID
	if !plan.ProjectID.IsUnknown() {
		projectID = plan.ProjectID.ValueString()
	}

	loc := &sharedmodels.HashicorpCloudLocationLocation{
		OrganizationID: r.client.Config.OrganizationID,
		ProjectID:      projectID,
	}
	res, err := packerv2.UpdateRunTaskConfig(ctx, r.client, loc,
		packermodels.HashicorpCloudPacker20230101RunTaskBehaviour(plan.OnUntrackedImage.ValueString()))
	if err != nil {
		resp.Diagnostics.AddError("Error creating run task config", err.Error())
		return
	}

	plan.ProjectID = types.StringValue(loc.ProjectID)
	plan.OrganizationID = types.StringValue(loc.OrganizationID)
	plan.OnUntrackedImage = behaviourValue(res.OnUntrackedImage)

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *resourcePackerRunTaskConfig) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state runTaskConfig

	// Read Terraform prior state into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	loc := &sharedmodels.HashicorpCloudLocationLocation{
		OrganizationID: state.OrganizationID.ValueString(),
		ProjectID:      state.ProjectID.ValueString(),
	}
	res, err := packerv2.GetRunTaskConfig(ctx, r.client, loc)
	if err != nil {
		if clients.IsResponseCodeNotFound(err) {
			// The registry no longer exists, so remove the resource from state.
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error retrieving run task config", err.Error())
		return
	}

	state.OnUntrackedImage = behaviourValue(res.OnUntrackedImage)

	// Save updated state into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *resourcePackerRunTaskConfig) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan runTaskConfig

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	loc := &sharedmodels.HashicorpCloudLocationLocation{
		OrganizationID: plan.OrganizationID.ValueString(),
		ProjectID:      plan.ProjectID.ValueString(),
	}
	res, err := packerv2.UpdateRunTaskConfig(ctx, r.client, loc,
		packermodels.HashicorpCloudPacker20230101RunTaskBehaviour(plan.OnUntrackedImage.ValueString()))
	if err != nil {
		resp.Diagnostics.AddError("Error updating run task config", err.Error())
		return
	}

	plan.OnUntrackedImage = behaviourValue(res.OnUntrackedImage)

	// Save updated state into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete only removes the resource from Terraform state. The run task config
// is left unchanged in HCP Packer.
func (r *resourcePackerRunTaskConfig) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}
