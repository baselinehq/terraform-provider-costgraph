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
		t.Skip("Set COSTGRAPH_TEST_STACKIT_SERVICE_ACCOUNT_KEY and COSTGRAPH_TEST_STACKIT_CUSTOMER_ACCOUNT_ID to a working STACKIT service account to run this lifecycle.")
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
	var replacedID string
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
				Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, "", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkPersisted("STACKIT"),
					resource.TestCheckResourceAttr("costgraph_focus_pull_integration.test", "provider_name", "stackit"),
					resource.TestCheckResourceAttr("costgraph_focus_pull_integration.test", "tenant_id", tenantID),
					resource.TestCheckResourceAttrSet("costgraph_focus_pull_integration.test", "provider_account_id"),
					resource.TestCheckResourceAttrSet("costgraph_focus_pull_integration.test", "connection_id"),
				),
			},
			{Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, "", ""), PlanOnly: true},
			{
				ResourceName: "costgraph_focus_pull_integration.test", ImportState: true, ImportStateVerify: true,
				// The API never returns credentials, so env cannot be recovered on import.
				ImportStateVerifyIgnore: []string{"env"},
			},
			{
				Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, `display_name = "Managed by Terraform"`, ""),
				Check:  checkPersisted("Managed by Terraform"),
			},
			{Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, `display_name = "Managed by Terraform"`, ""), PlanOnly: true},
			{
				Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, "", ""),
				PreConfig: func() {
					connections, err := client.ListConnections(context.Background())
					if err != nil {
						t.Fatal(err)
					}
					for _, connection := range connections {
						if connection.Provider == "stackit" && connection.TenantID == tenantID {
							if err := client.DeleteConnection(context.Background(), connection.ID); err != nil {
								t.Fatal(err)
							}
							return
						}
					}
					t.Fatal("connection missing before external-deletion check")
				},
				Check: checkPersisted("STACKIT"),
			},
			{
				Config: pullIntegrationConfig(serviceAccountKey, customerAccountID, "", ""),
				PreConfig: func() {
					connections, err := client.ListConnections(context.Background())
					if err != nil {
						t.Fatal(err)
					}
					for _, connection := range connections {
						if connection.Provider == "stackit" && connection.TenantID == tenantID {
							replacedID = connection.ID
							return
						}
					}
					t.Fatal("connection missing before replacement check")
				},
				Check: func(state *terraform.State) error {
					if state.RootModule().Resources["costgraph_focus_pull_integration.test"].Primary.ID == replacedID {
						return fmt.Errorf("changing the settings did not replace the connection")
					}
					if _, err := client.GetConnection(context.Background(), replacedID); !isNotFound(err) {
						return fmt.Errorf("the replaced connection was not removed")
					}
					return nil
				},
			},
		},
	})
}

func pullIntegrationConfig(serviceAccountKey, customerAccountID, extra, tenantID string) string {
	tenant := ""
	if tenantID != "" {
		tenant = fmt.Sprintf("tenant_id = %q", tenantID)
	}
	return fmt.Sprintf(`
provider "costgraph" {}

resource "costgraph_focus_pull_integration" "test" {
  provider_name = "stackit"
  %s
  %s

  env = {
    STACKIT_SERVICE_ACCOUNT_KEY = %q
    STACKIT_CUSTOMER_ACCOUNT_ID = %q
  }
}
`, tenant, extra, serviceAccountKey, customerAccountID)
}
