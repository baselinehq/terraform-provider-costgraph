terraform {
  required_providers {
    costgraph = {
      source  = "baselinehq/costgraph"
      version = "~> 0.3.0"
    }
    helm = {
      source  = "hashicorp/helm"
      version = "3.3.0"
    }
  }
}

provider "costgraph" {}

provider "helm" {
  kubernetes = {
    config_path    = pathexpand(var.kubeconfig_path)
    config_context = var.kube_context
  }
}

variable "costgraph_tenant_name" {
  description = "Exact, case-sensitive name of the existing tenant that owns the operator's collection credential."
  type        = string
}

variable "kubeconfig_path" {
  description = "Local kubeconfig file for the target cluster."
  type        = string
  default     = "~/.kube/config"
}

variable "kube_context" {
  description = "Explicit kubeconfig context of the existing cluster to monitor."
  type        = string
}

variable "collector_namespace" {
  description = "Existing namespace containing the operator's Secret."
  type        = string
  default     = "costgraph"
}

variable "collector_secret_name" {
  description = "Existing Secret containing the tenant-bound collection credential under apiKey. Terraform never reads its contents."
  type        = string
  default     = "costgraph-collector"
}

variable "collector_api_url" {
  description = "CostGraph API base URL for the operator, including a reverse-proxy prefix when required."
  type        = string
  default     = "https://api.costgraph.ai"
}

data "costgraph_tenant" "production" {
  name = var.costgraph_tenant_name
}

resource "costgraph_kubernetes_cluster" "production" {
  name      = "production-aks"
  tenant_id = data.costgraph_tenant.production.id
}

resource "helm_release" "costgraph_operator" {
  name       = "costgraph-operator"
  repository = "https://charts.costgraph.ai"
  chart      = "costgraph-operator"
  version    = "0.8.27"
  namespace  = var.collector_namespace

  values = [yamlencode({
    global = {
      clusterName       = costgraph_kubernetes_cluster.production.name
      existingSecret    = var.collector_secret_name
      existingSecretKey = "apiKey"
      backendURL        = var.collector_api_url
    }
  })]
}
