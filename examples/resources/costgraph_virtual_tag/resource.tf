variable "tenant_name" {
  type        = string
  description = "Exact name of the tenant authorized by the CostGraph API key."
}


data "costgraph_tenant" "production" {
  name = var.tenant_name
}
resource "costgraph_virtual_tag" "team" {
  tenant_id   = data.costgraph_tenant.production.id
  key         = "team"
  description = "Teams responsible for billing records"

  rules = [
    {
      rule_key   = "payments"
      scope      = "billing"
      expression = "bill.resource_name.startsWith(\"payments-\")"
      value      = "payments"
    },
    {
      rule_key       = "provider-owner"
      scope          = "billing"
      expression     = "\"owner\" in bill.tags"
      inherited_from = "bill.tags[\"owner\"]"
    },
    {
      rule_key   = "aws-fallback"
      scope      = "billing"
      expression = "bill.provider == \"aws\""
      value      = "platform"
      active     = false
    }
  ]
}
