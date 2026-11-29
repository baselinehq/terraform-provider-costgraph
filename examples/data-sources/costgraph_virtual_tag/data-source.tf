variable "tenant_name" {
  type = string
}


data "costgraph_tenant" "production" {
  name = var.tenant_name
}
data "costgraph_virtual_tag" "team" {
  tenant_id = data.costgraph_tenant.production.id
  key       = "team"
}

output "ordered_rules" {
  value = data.costgraph_virtual_tag.team.rules
}
