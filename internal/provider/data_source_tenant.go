package provider

import (
	"context"
	"regexp"
	"slices"
	"strings"

	costgraph "github.com/baselinehq/costgraph-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = &tenantDataSource{}
var _ datasource.DataSourceWithConfigValidators = &tenantDataSource{}

type tenantDataSource struct {
	client *costgraph.Client
}

type tenantDataSourceModel struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	OrganizationID types.String `tfsdk:"organization_id"`
}

func NewTenantDataSource() datasource.DataSource {
	return &tenantDataSource{}
}

func (d *tenantDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tenant"
}

func (d *tenantDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Find a tenant by UUID or exact name and use its ID in other resources. Set exactly one of id or name. An active organization owner with organization:manage can search the same organization. Other keys search only tenants exposed by their identity. Missing or ambiguous names return an error. Looking up a tenant does not grant access to its resources.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Tenant UUID. Set this or name. When name is set, returns the matching tenant UUID.",
				Validators: []validator.String{stringvalidator.RegexMatches(
					regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`), "Use a tenant UUID.",
				)},
			},
			"name": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Exact, case-sensitive tenant name. Set this or id. When id is set, returns the tenant name. A name must identify exactly one authorized tenant.",
				Validators:          []validator.String{trimmedStringValidator{}},
			},
			"organization_id": schema.StringAttribute{Computed: true, MarkdownDescription: "UUID of the organization associated with the API key."},
		},
	}
}

func (d *tenantDataSource) ConfigValidators(context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("name")),
	}
}

func (d *tenantDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*costgraph.Client)
	if !ok {
		resp.Diagnostics.AddError("Invalid provider client", "The provider did not configure a CostGraph management client.")
		return
	}
	d.client = client
}

func (d *tenantDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config tenantDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	identity, err := d.client.CurrentIdentity(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Could not read tenant", err.Error())
		return
	}
	if identity.OrganizationID == nil || *identity.OrganizationID == "" {
		resp.Diagnostics.AddError("Organization is missing", "The configured credential did not return an organization identity.")
		return
	}
	byName := !config.Name.IsNull()
	management := slices.Contains(identity.PermissionScopes, costgraph.ScopeOrganizationManage)
	if management && !byName {
		tenant, err := d.client.GetTenant(ctx, *identity.OrganizationID, config.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Could not read tenant", err.Error())
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, tenantDataSourceModel{
			ID: config.ID, Name: types.StringValue(tenant.Name), OrganizationID: types.StringValue(tenant.OrganizationID),
		})...)
		return
	}
	tenants := identity.Tenants
	if management {
		managed, err := d.client.ListTenants(ctx, *identity.OrganizationID)
		if err != nil {
			resp.Diagnostics.AddError("Could not list tenants", err.Error())
			return
		}
		tenants = make([]costgraph.Tenant, len(managed))
		for i, tenant := range managed {
			tenants[i] = costgraph.Tenant{ID: tenant.ID, Name: tenant.Name}
		}
	}
	var matched *costgraph.Tenant
	for i, tenant := range tenants {
		if byName && tenant.Name != config.Name.ValueString() || !byName && !strings.EqualFold(tenant.ID, config.ID.ValueString()) {
			continue
		}
		if matched != nil {
			resp.Diagnostics.AddError("Tenant name is ambiguous", "More than one authorized tenant has this exact name. Set id to the intended tenant UUID instead.")
			return
		}
		matched = &tenants[i]
	}
	if matched != nil {
		id := config.ID
		if byName {
			id = types.StringValue(matched.ID)
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, tenantDataSourceModel{
			ID: id, Name: types.StringValue(matched.Name), OrganizationID: types.StringPointerValue(identity.OrganizationID),
		})...)
		return
	}
	if byName {
		resp.Diagnostics.AddError("Tenant is unavailable", "No authorized tenant matches this exact name. Check its spelling and capitalization, the configured API URL, and the key's tenant access. Set id to use a tenant UUID instead.")
		return
	}
	resp.Diagnostics.AddError("Tenant is unavailable", "The configured API key does not expose a tenant with this UUID. Check the tenant ID and the key's tenant access.")
}
