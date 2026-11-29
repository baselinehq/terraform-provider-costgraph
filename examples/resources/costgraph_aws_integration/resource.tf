data "costgraph_tenant" "production" {
  name = "production"
}

resource "costgraph_aws_integration" "production" {
  tenant_id                     = data.costgraph_tenant.production.id
  billing_account_id            = "123456789012"
  display_name                  = "Production AWS"
  region                        = "us-east-2"
  bucket                        = "example-focus-export"
  prefix                        = "billing/FOCUS/"
  role_arn                      = "arn:aws:iam::123456789012:role/CostGraphRead"
  activate_cost_allocation_tags = false
}
