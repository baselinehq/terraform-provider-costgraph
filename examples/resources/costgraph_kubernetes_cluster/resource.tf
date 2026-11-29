provider "costgraph" {}

variable "tenant_name" {
  description = "Exact name of the tenant that owns the operator's collection credential."
  type        = string
}


data "costgraph_tenant" "production" {
  name = var.tenant_name
}
resource "costgraph_kubernetes_cluster" "production" {
  name      = "production-aks"
  tenant_id = data.costgraph_tenant.production.id
}
