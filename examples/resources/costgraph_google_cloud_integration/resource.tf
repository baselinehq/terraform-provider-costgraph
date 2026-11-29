data "costgraph_tenant" "production" {
  name = "production"
}

resource "costgraph_google_cloud_integration" "production" {
  tenant_id          = data.costgraph_tenant.production.id
  billing_account_id = "012345-ABCDEF-6789AB"
  display_name       = "Production Google Cloud"
  query_project      = "billing-export-project"
  target_principal   = "costgraph-reader@billing-export-project.iam.gserviceaccount.com"
}
