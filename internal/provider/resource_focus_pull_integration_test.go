package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	costgraph "github.com/baselinehq/costgraph-go"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccFocusPullIntegration proves the pull lifecycle against a real
// deployment. The connect endpoint verifies credentials by reading a day of
// billing data, so it needs a working provider account rather than a fixture.
func TestAccFocusPullIntegration(t *testing.T) {
	if os.Getenv("TF_ACC") != "1" {
		t.Skip("Set TF_ACC=1 and configure an isolated CostGraph test deployment to run this lifecycle.")
	}
	apiURL, apiKey := os.Getenv("COSTGRAPH_TEST_API_URL"), os.Getenv("COSTGRAPH_TEST_API_KEY")
	tenantID := os.Getenv("COSTGRAPH_TEST_TENANT_ID")
	serviceAccountKey := os.Getenv("COSTGRAPH_TEST_STACKIT_SERVICE_ACCOUNT_KEY")
	customerAccountID := os.Getenv("COSTGRAPH_TEST_STACKIT_CUSTOMER_ACCOUNT_ID")
	if apiURL == "" || apiKey == "" || tenantID == "" {
		t.Fatal("COSTGRAPH_TEST_API_URL, COSTGRAPH_TEST_API_KEY, and COSTGRAPH_TEST_TENANT_ID must identify an isolated test deployment")
	}
	if serviceAccountKey == "" || customerAccountID == "" {
		t.Fatal("COSTGRAPH_TEST_STACKIT_SERVICE_ACCOUNT_KEY and COSTGRAPH_TEST_STACKIT_CUSTOMER_ACCOUNT_ID must identify a working STACKIT service account")
	}
	t.Setenv("COSTGRAPH_API_URL", apiURL)
	t.Setenv("COSTGRAPH_API_KEY", apiKey)
	client, err := costgraph.New(apiURL, apiKey)
	if err != nil {
		t.Fatal(err)
	}
	checkPersisted := func(name string) resource.TestCheckFunc {
		return func(state *terraform.State) error {
			record, ok := state.RootModule().Resources["costgraph_focus_pull_integration.test"]
			if !ok {
				return fmt.Errorf("FOCUS pull connection missing from Terraform state")
			}
			connection, err := client.GetConnection(context.Background(), record.Primary.ID)
			if err != nil {
				return err
			}
			if connection.DisplayName != name || connection.TenantID != tenantID || connection.IngestMode != "pull" {
				return fmt.Errorf("CostGraph persisted connection does not match the planned configuration")
			}
			if connection.Provider != "stackit" || connection.ProviderAccountID == "" {
				return fmt.Errorf("CostGraph did not record the provider and billing account")
			}
			return nil
		}
	}
	var createdID, replacedID, recreatedID string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"costgraph": providerserver.NewProtocol6WithError(New("test")()),
		},
		CheckDestroy: func(state *terraform.State) error {
			for _, record := range state.RootModule().Resources {
				if record.Type != "costgraph_focus_pull_integration" {
					continue
				}
				_, err := client.GetConnection(context.Background(), record.Primary.ID)
				if !isNotFound(err) {
					return fmt.Errorf("connection was not confirmed absent after destroy")
				}
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config:      pullIntegrationConfig(serviceAccountKey, customerAccountID, "", "A0000000-0000-0000-0000-000000000001"),
				ExpectError: regexp.MustCompile("Use a lowercase tenant UUID"),
			},
			{
				Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, "", tenantID),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkPersisted("STACKIT"),
					resource.TestCheckResourceAttr("costgraph_focus_pull_integration.test", "provider_name", "stackit"),
					resource.TestCheckResourceAttr("costgraph_focus_pull_integration.test", "tenant_id", tenantID),
					resource.TestCheckResourceAttrSet("costgraph_focus_pull_integration.test", "provider_account_id"),
					resource.TestCheckResourceAttrSet("costgraph_focus_pull_integration.test", "connection_id"),
					captureID(&createdID),
				),
			},
			{Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, "", tenantID), PlanOnly: true},
			{
				ResourceName: "costgraph_focus_pull_integration.test", ImportState: true, ImportStateVerify: true,
				// The API never returns credentials, so env cannot be recovered on import.
				ImportStateVerifyIgnore: []string{"env"},
			},
			{
				// Persist the imported state, which has no env because the API never
				// returns credentials. The next step then starts from that state.
				ResourceName: "costgraph_focus_pull_integration.test", ImportState: true, ImportStatePersist: true,
			},
			{
				// Managing an imported connection needs no credentials: omitting env
				// must leave the connection in place.
				Config: pullIntegrationConfig("", "", "", tenantID),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkPersisted("STACKIT"),
					func(state *terraform.State) error {
						if state.RootModule().Resources["costgraph_focus_pull_integration.test"].Primary.ID != createdID {
							return fmt.Errorf("managing an imported connection without env replaced it")
						}
						return nil
					},
				),
			},
			{Config: pullIntegrationConfig("", "", "", tenantID), PlanOnly: true},
			{
				// The API cannot change credentials, so setting env on the imported
				// state must replace the connection and send the credentials to CostGraph.
				Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, "", tenantID),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkPersisted("STACKIT"),
					checkEnvMatches(serviceAccountKey),
					func(state *terraform.State) error {
						if state.RootModule().Resources["costgraph_focus_pull_integration.test"].Primary.ID == createdID {
							return fmt.Errorf("setting env on an imported connection did not replace it")
						}
						return nil
					},
					captureID(&replacedID),
				),
			},
			{
				Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, `display_name = "Managed by Terraform"`, tenantID),
				Check:  checkPersisted("Managed by Terraform"),
			},
			{Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, `display_name = "Managed by Terraform"`, tenantID), PlanOnly: true},
			{
				// Delete the connection out of band; Terraform must recreate it with a new id.
				Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, "", tenantID),
				PreConfig: func() {
					if err := client.DeleteConnection(context.Background(), replacedID); err != nil {
						t.Fatal(err)
					}
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					checkPersisted("STACKIT"),
					captureID(&recreatedID),
					func(*terraform.State) error {
						if recreatedID == replacedID {
							return fmt.Errorf("recreating the connection did not assign a new id")
						}
						if _, err := client.GetConnection(context.Background(), replacedID); !isNotFound(err) {
							return fmt.Errorf("the deleted connection was not confirmed absent")
						}
						return nil
					},
				),
			},
			{
				// A rename updates in place and keeps the id.
				Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, `display_name = "Renamed in place"`, tenantID),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkPersisted("Renamed in place"),
					func(state *terraform.State) error {
						if state.RootModule().Resources["costgraph_focus_pull_integration.test"].Primary.ID != recreatedID {
							return fmt.Errorf("renaming the connection replaced it instead of updating in place")
						}
						return nil
					},
				),
			},
		},
	})
}

// checkEnvMatches compares the stored service account key without echoing it in
// a failure message, since the value is a secret.
func checkEnvMatches(expected string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		record, ok := state.RootModule().Resources["costgraph_focus_pull_integration.test"]
		if !ok || record.Primary == nil {
			return fmt.Errorf("FOCUS pull connection missing from Terraform state")
		}
		if record.Primary.Attributes["env.STACKIT_SERVICE_ACCOUNT_KEY"] != expected {
			return fmt.Errorf("stored STACKIT_SERVICE_ACCOUNT_KEY does not match the configured value")
		}
		return nil
	}
}

// captureID records the resource's id from Terraform state so later steps can
// act on exactly this connection rather than selecting one by provider and tenant.
func captureID(target *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		record, ok := state.RootModule().Resources["costgraph_focus_pull_integration.test"]
		if !ok {
			return fmt.Errorf("FOCUS pull connection missing from Terraform state")
		}
		*target = record.Primary.ID
		return nil
	}
}

func pullIntegrationConfig(serviceAccountKey, customerAccountID, extra, tenantID string) string {
	tenant := ""
	if tenantID != "" {
		tenant = fmt.Sprintf("tenant_id = %q", tenantID)
	}
	env := ""
	if serviceAccountKey != "" || customerAccountID != "" {
		env = fmt.Sprintf(`
  env = {
    STACKIT_SERVICE_ACCOUNT_KEY = %q
    STACKIT_CUSTOMER_ACCOUNT_ID = %q
  }
`, serviceAccountKey, customerAccountID)
	}
	return fmt.Sprintf(`
provider "costgraph" {}

resource "costgraph_focus_pull_integration" "test" {
  provider_name = "stackit"
  %s
  %s
%s}
`, tenant, extra, env)
}
