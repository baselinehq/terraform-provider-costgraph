resource "costgraph_focus_pull_integration" "stackit" {
  provider_name = "stackit"
  display_name  = "STACKIT production"

  env = {
    STACKIT_SERVICE_ACCOUNT_KEY = var.stackit_service_account_key
    STACKIT_CUSTOMER_ACCOUNT_ID = var.stackit_customer_account_id
  }
}

output "stackit_connection_id" {
  value = costgraph_focus_pull_integration.stackit.connection_id
}
