// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package runtaskconfig

import (
	"context"

	packermodels "github.com/hashicorp/hcp-sdk-go/clients/cloud-packer-service/stable/2023-01-01/models"
	sharedmodels "github.com/hashicorp/hcp-sdk-go/clients/cloud-shared/v1/models"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-provider-hcp/internal/clients/packerv2"
	"github.com/hashicorp/terraform-provider-hcp/internal/provider/customtypes"
	"github.com/hashicorp/terraform-provider-hcp/internal/provider/packer/utils"
	"github.com/hashicorp/terraform-provider-hcp/internal/provider/packer/utils/base"
	"github.com/hashicorp/terraform-provider-hcp/internal/provider/packer/utils/location"
)

func NewDataSource() datasource.DataSource {
	params := base.DataSourceParams{
		TypeName:   "run_task_config",
		PrettyName: "Run Task Config",
		Schema: schema.Schema{
			Description: "The HCP Packer Run Task Config data source retrieves how the HCP Packer run task behaves when it validates images.",
			Attributes: map[string]schema.Attribute{
				// Computed Outputs
				"on_untracked_image": schema.StringAttribute{
					Description: "The run task behaviour when an untracked image is detected. One of `WARN`, `FAIL`, or `UNSET` if no behaviour has been configured.",
					Computed:    true,
				},
			},
		},
	}

	return &dataSource{
		DataSourceBase: base.NewPackerDataSource(params),
	}
}

type dataSource struct {
	base.DataSourceBase
}

var _ datasource.DataSource = &dataSource{}

type dataSourceModel struct {
	ProjectID      customtypes.UUIDValue `tfsdk:"project_id"`
	OrganizationID customtypes.UUIDValue `tfsdk:"organization_id"`

	OnUntrackedImage basetypes.StringValue `tfsdk:"on_untracked_image"`
}

var _ location.Location = dataSourceModel{}

func (m dataSourceModel) GetOrganizationID() string {
	return m.OrganizationID.ValueString()
}

func (m dataSourceModel) GetProjectID() string {
	return m.ProjectID.ValueString()
}

func (m *dataSourceModel) populateFromLocationIfEmpty(location location.Location) {
	if m.ProjectID.IsNull() || m.ProjectID.ValueString() == "" {
		m.ProjectID = customtypes.NewUUIDValue(location.GetProjectID())
	}
	if m.OrganizationID.IsNull() || m.OrganizationID.ValueString() == "" {
		m.OrganizationID = customtypes.NewUUIDValue(location.GetOrganizationID())
	}
}

func (d *dataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	// Get and validate config model from the request
	var model dataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)

	// Get and validate client
	client := d.Client()
	resp.Diagnostics.Append(utils.CheckClient(client)...)

	// Check for errors from previous steps
	if resp.Diagnostics.HasError() {
		return
	}

	model.populateFromLocationIfEmpty(client)

	config, err := packerv2.GetRunTaskConfig(ctx, client, &sharedmodels.HashicorpCloudLocationLocation{
		OrganizationID: model.GetOrganizationID(),
		ProjectID:      model.GetProjectID(),
	})
	if err != nil {
		resp.Diagnostics.AddError(
			"failed to get Run Task Config, received an error from the HCP Packer API",
			err.Error(),
		)
		return
	}

	onUntrackedImage := string(packermodels.HashicorpCloudPacker20230101RunTaskBehaviourUNSET)
	if config.OnUntrackedImage != nil {
		onUntrackedImage = string(*config.OnUntrackedImage)
	}
	model.OnUntrackedImage = types.StringValue(onUntrackedImage)

	// Set the state from the data source model and append any errors to the response
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}
