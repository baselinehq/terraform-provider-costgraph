variable "datadog_access_token" {
  type        = string
  sensitive   = true
  description = "Datadog service access token scoped to usage_read and billing_read."
}

resource "costgraph_focus_pull_integration" "datadog" {
  provider_name = "datadog"
  display_name  = "Datadog production"

  env = {
    DATADOG_ACCESS_TOKEN = var.datadog_access_token
    DATADOG_SITE         = "datadoghq.com"
  }
}
