data "costgraph_organisation" "current" {}

output "organization_id" {
  value = data.costgraph_organisation.current.id
}
