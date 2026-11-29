variable "tenant_name" {
  type = string
}


data "costgraph_tenant" "production" {
  name = var.tenant_name
}
data "costgraph_virtual_tags" "available" {
  tenant_id = data.costgraph_tenant.production.id
}

output "virtual_tag_keys" {
  value = data.costgraph_virtual_tags.available.keys
}
