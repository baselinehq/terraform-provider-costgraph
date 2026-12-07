variable "openai_admin_key" {
  type        = string
  sensitive   = true
  description = "OpenAI admin key with the api.usage.read scope."
}

variable "openai_org_id" {
  type        = string
  description = "OpenAI organization whose charges CostGraph reads, in the form org-...."
}

resource "costgraph_focus_pull_integration" "openai" {
  provider_name = "openai"
  display_name  = "OpenAI production"

  env = {
    OPENAI_ADMIN_KEY = var.openai_admin_key
    OPENAI_ORG_ID    = var.openai_org_id
  }
}
