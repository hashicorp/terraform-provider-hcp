// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package runtaskconfig_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	packermodels "github.com/hashicorp/hcp-sdk-go/clients/cloud-packer-service/stable/2023-01-01/models"
	sharedmodels "github.com/hashicorp/hcp-sdk-go/clients/cloud-shared/v1/models"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-provider-hcp/internal/clients/packerv2"
	"github.com/hashicorp/terraform-provider-hcp/internal/provider/acctest"
	"github.com/hashicorp/terraform-provider-hcp/internal/provider/packer/testutils/testclient"
)

func TestAcc_Packer_RunTaskConfigResource(t *testing.T) {
	// A location is required to upsert the Packer Registry
	// Because of this we have to verify that the acceptance test value is set here, because the acceptance test check normally only occurs inside of resource.Test
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("Acceptance tests skipped unless env '%s' set",
			resource.EnvTfAcc)
		return
	}
	loc := acctest.DefaultProjectLocation(t)
	sdkLoc := &sharedmodels.HashicorpCloudLocationLocation{
		OrganizationID: loc.GetOrganizationID(),
		ProjectID:      loc.GetProjectID(),
	}
	var originalBehaviour *packermodels.HashicorpCloudPacker20230101RunTaskBehaviour

	// Must not be Parallel, the run task config is shared by the whole registry
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		PreCheck: func() {
			acctest.PreCheck(t)
			testclient.UpsertRegistry(t, loc, nil)
			res, err := packerv2.GetRunTaskConfig(context.Background(), acctest.HCPClients(t), sdkLoc)
			if err != nil {
				t.Fatalf("failed to get run task config before test: %v", err)
			}
			originalBehaviour = res.OnUntrackedImage
			t.Cleanup(func() {
				// UNSET cannot be restored because the API ignores it in updates.
				if originalBehaviour == nil || *originalBehaviour == packermodels.HashicorpCloudPacker20230101RunTaskBehaviourUNSET {
					return
				}
				if _, err := packerv2.UpdateRunTaskConfig(context.Background(), acctest.HCPClients(t), sdkLoc, *originalBehaviour); err != nil {
					t.Errorf("failed to restore run task config after test: %v", err)
				}
			})
		},
		CheckDestroy: func(state *terraform.State) error {
			// Destroying the resource must leave the behaviour unchanged.
			return testAccCheckRunTaskConfigAPI(t, sdkLoc, "FAIL")(state)
		},
		Steps: []resource.TestStep{
			{ // Check that only WARN and FAIL are accepted
				Config:      testAccPackerRunTaskConfig("UNSET"),
				ExpectError: regexp.MustCompile(`value must be one of`),
			},
			{
				Config: testAccPackerRunTaskConfig("WARN"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("hcp_packer_run_task_config.example", "on_untracked_image", "WARN"),
					resource.TestCheckResourceAttr("hcp_packer_run_task_config.example", "project_id", loc.GetProjectID()),
					resource.TestCheckResourceAttr("hcp_packer_run_task_config.example", "organization_id", loc.GetOrganizationID()),
					testAccCheckRunTaskConfigAPI(t, sdkLoc, "WARN"),
				),
			},
			{ // Check that the behaviour can be updated in place
				Config: testAccPackerRunTaskConfig("FAIL"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("hcp_packer_run_task_config.example", "on_untracked_image", "FAIL"),
					testAccCheckRunTaskConfigAPI(t, sdkLoc, "FAIL"),
				),
			},
			{ // Check that a change made outside Terraform is reverted to the config
				PreConfig: func() {
					if _, err := packerv2.UpdateRunTaskConfig(context.Background(), acctest.HCPClients(t), sdkLoc,
						packermodels.HashicorpCloudPacker20230101RunTaskBehaviourWARN); err != nil {
						t.Fatalf("failed to update run task config before test step: %v", err)
					}
				},
				Config: testAccPackerRunTaskConfig("FAIL"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("hcp_packer_run_task_config.example", "on_untracked_image", "FAIL"),
					testAccCheckRunTaskConfigAPI(t, sdkLoc, "FAIL"),
				),
			},
		},
	})
}

// testAccCheckRunTaskConfigAPI checks the behaviour stored in HCP Packer.
func testAccCheckRunTaskConfigAPI(t *testing.T, loc *sharedmodels.HashicorpCloudLocationLocation, expected string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		res, err := packerv2.GetRunTaskConfig(context.Background(), acctest.HCPClients(t), loc)
		if err != nil {
			return err
		}
		var got string
		if res.OnUntrackedImage != nil {
			got = string(*res.OnUntrackedImage)
		}
		if got != expected {
			return fmt.Errorf("expected on_untracked_image to be %q in HCP Packer, got %q", expected, got)
		}
		return nil
	}
}

func testAccPackerRunTaskConfig(onUntrackedImage string) string {
	return fmt.Sprintf(`
resource "hcp_packer_run_task_config" "example" {
	on_untracked_image = %q
}`, onUntrackedImage)
}
