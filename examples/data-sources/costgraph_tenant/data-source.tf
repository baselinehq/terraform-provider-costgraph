variable "tenant_name" {
  type = string
}

data "costgraph_tenant" "current" {
  name = var.tenant_name
}

output "tenant_id" {
  value = data.costgraph_tenant.current.id
}
