// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package runtaskconfig_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-hcp/internal/provider/acctest"
	"github.com/hashicorp/terraform-provider-hcp/internal/provider/packer/testutils/testclient"
)

func TestAcc_Packer_Data_RunTaskConfig(t *testing.T) {
	// This is also checked further inside resource.ParallelTest, but we need to
	// check it here because the next like DefaultProjectLocation tries to create the provider
	// client, which it doesn't work in all evirnoments.
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("Acceptance tests skipped unless env '%s' set",
			resource.EnvTfAcc)
		return
	}

	loc := acctest.DefaultProjectLocation(t)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck: func() {
			acctest.PreCheck(t)
			testclient.UpsertRegistry(t, loc, nil)
		},
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{ // Check that the data source reads the run task config
				Config: `data "hcp_packer_run_task_config" "example" {}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestMatchResourceAttr("data.hcp_packer_run_task_config.example", "on_untracked_image", regexp.MustCompile(`^(WARN|FAIL|UNSET)$`)),
					resource.TestCheckResourceAttr("data.hcp_packer_run_task_config.example", "project_id", loc.GetProjectID()),
					resource.TestCheckResourceAttr("data.hcp_packer_run_task_config.example", "organization_id", loc.GetOrganizationID()),
				),
			},
		},
	})
}
