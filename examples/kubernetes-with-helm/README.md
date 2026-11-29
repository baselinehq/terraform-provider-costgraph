# Register a cluster and install the operator

Use this example with an existing Kubernetes cluster, namespace, and collection Secret. Terraform reserves the CostGraph registration and Helm installs the operator with the same name. The reference to the registration also orders removal of the Helm release before disconnection.

## Requirements

Use CostGraph provider 0.3.0 or later. The tenant data source requires a name and returns the tenant ID for the registration.

Set `COSTGRAPH_API_KEY` to an organization owner's user API key explicitly granted `organization:manage`. Set `COSTGRAPH_API_URL` when managing a self-hosted deployment. The deployment must include the Kubernetes registration management API.

The existing Secret must contain a separate tenant-bound collection credential with `operator:read` and `operator:write` under `apiKey`. Its tenant must match the tenant returned by `data.costgraph_tenant.production`. Keep the organization-management key outside the cluster. This example never reads a Secret or puts credential values in Terraform state.

## Select a tenant

Set `costgraph_tenant_name` to the existing tenant's exact name, including capitalization. The data source returns its UUID, which the cluster registration uses as `tenant_id`. It does not create a tenant or change the key's permissions.

If several authorized tenants share the name, give the intended tenant a unique name before looking it up. The data source reports an error for missing or ambiguous names.

## Plan the installation

Choose `kube_context` explicitly. Run `terraform init`, then review the plan before applying to your cluster.

```sh
terraform plan \
  -var='costgraph_tenant_name=production' \
  -var='kube_context=production'
```

## Import an existing registration

An active cluster with this name in the tenant must be imported rather than created again. Import uses the existing cluster UUID.

```sh
terraform import costgraph_kubernetes_cluster.production 00000000-0000-0000-0000-000000000002
```

## Remove the registration

Destroying the registration retains historical records and blocks further collection. Explicitly creating a new registration for a disconnected name assigns a fresh UUID. Observed versions, health, and inventory remain owned by the operator.
