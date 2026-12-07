package provider

import (
	"context"
	"fmt"
	"regexp"

	costgraph "github.com/baselinehq/costgraph-go"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.ResourceWithConfigure = &focusPullIntegrationResource{}
var _ resource.ResourceWithImportState = &focusPullIntegrationResource{}
var _ resource.ResourceWithValidateConfig = &focusPullIntegrationResource{}

type focusPullIntegrationResource struct {
	client *costgraph.Client
}

type focusPullIntegrationModel struct {
	ID                types.String `tfsdk:"id"`
	ConnectionID      types.String `tfsdk:"connection_id"`
	Provider          types.String `tfsdk:"provider_name"`
	ProviderAccountID types.String `tfsdk:"provider_account_id"`
	TenantID          types.String `tfsdk:"tenant_id"`
	DisplayName       types.String `tfsdk:"display_name"`
	SubAccountID      types.String `tfsdk:"sub_account_id"`
	Env               types.Map    `tfsdk:"env"`
}

func NewFocusPullIntegrationResource() resource.Resource {
	return &focusPullIntegrationResource{}
}

func (r *focusPullIntegrationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_focus_pull_integration"
}

func (r *focusPullIntegrationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Connect a provider whose billing data CostGraph pulls on a schedule, such as stackit. CostGraph verifies the settings by reading a day of billing data before it stores them, so a successful apply means the credentials work. The provider's settings are passed in `env` under the names the provider catalog reports. This resource has no settings update: changing `env`, `provider_name`, `provider_account_id`, `sub_account_id`, or `tenant_id` replaces the connection. Only `display_name` renames in place. Destroying the resource disconnects the provider and removes its cost data from cost views. `env` is required to create a connection. The API never returns credentials, so an imported connection has none in state; omit `env` to manage it as it is, or set it to replace the connection with one that uses those credentials.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true, MarkdownDescription: "Connection UUID used for management and import.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"connection_id": schema.StringAttribute{
				Computed: true, MarkdownDescription: "Public connection ID beginning with fpc_. Use id for import.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"provider_name": schema.StringAttribute{
				Required: true, MarkdownDescription: "Provider slug from the CostGraph provider catalog, such as stackit, using lowercase letters and digits. Changing it replaces the connection.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z0-9]+$`), "Use a provider slug with lowercase letters and digits."),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"env": schema.MapAttribute{
				ElementType: types.StringType, Optional: true, Sensitive: true,
				MarkdownDescription: "Provider settings keyed by the environment variable names the provider catalog reports, such as STACKIT_SERVICE_ACCOUNT_KEY and STACKIT_CUSTOMER_ACCOUNT_ID. Required to create a connection. The API rejects keys the provider does not declare. Values are stored in Terraform state, so treat the state as a secret. Credentials are immutable: the API has no endpoint to change them, so changing any value replaces the connection, while removing `env` keeps the connection in place. The API never returns credentials, so an imported connection has no stored `env`; omit it to manage the connection as it is, or set it to replace the connection with one that uses those credentials.",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.RequiresReplaceIf(
						func(_ context.Context, req planmodifier.MapRequest, resp *mapplanmodifier.RequiresReplaceIfFuncResponse) {
							// Removing env from a connection that has credentials would
							// replace it with one Create cannot build. Keep it in place and
							// let ValidateConfig report the removal instead.
							resp.RequiresReplace = !req.PlanValue.IsNull()
						},
						"Replace the connection when the stored credentials change.",
						"Replace the connection when the stored credentials change. Removing `env` keeps the connection in place.",
					),
				},
			},
			"provider_account_id": schema.StringAttribute{
				Optional: true, Computed: true,
				MarkdownDescription: "Billing account the credentials bill to. Omit it to let CostGraph derive the account from the credentials. When `sub_account_id` is set the API stores the account scoped as `account#project`, so write that form to avoid a diff. Changing it replaces the connection.",
				Validators:          []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "The billing account identifier must not be blank.")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"sub_account_id": schema.StringAttribute{
				Optional: true, MarkdownDescription: "Limits the connection to one project, account, or subscription inside the billing account, so other tenants can connect the others. Changing it replaces the connection.",
				Validators:    []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "The sub-account identifier must not be blank.")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"tenant_id": schema.StringAttribute{
				Optional: true, Computed: true, MarkdownDescription: "Lowercase tenant UUID. Defaults to the tenant of the API key when the key has exactly one. The key must have access to this tenant. Changing it replaces the connection.",
				Validators:    []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`), "Use a lowercase tenant UUID.")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"display_name": schema.StringAttribute{
				Optional: true, Computed: true, MarkdownDescription: "Name shown in CostGraph. Defaults to the provider's display name when created. Updates rename the connection in place. Omitting this after creation keeps the existing name.",
				Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "The display name must not be blank.")},
			},
		},
	}
}

func (r *focusPullIntegrationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*costgraph.Client)
	if !ok {
		resp.Diagnostics.AddError("Invalid provider client", "The provider did not configure a CostGraph management client.")
		return
	}
	r.client = client
}

// ValidateConfig rejects an empty env, which the API would refuse. A null env is
// allowed because an imported connection has none: the API never returns
// credentials. Create still requires env, since a new connection needs it.
func (r *focusPullIntegrationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config focusPullIntegrationModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.Env.IsNull() || config.Env.IsUnknown() {
		return
	}
	if len(config.Env.Elements()) == 0 {
		resp.Diagnostics.AddAttributeError(
			path.Root("env"),
			"Empty provider settings",
			"Set env with the provider settings CostGraph needs to read billing data, or omit it to manage an imported connection as it is.",
		)
	}
}

func (r *focusPullIntegrationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan focusPullIntegrationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.Env.IsNull() || len(plan.Env.Elements()) == 0 {
		resp.Diagnostics.AddAttributeError(path.Root("env"), "Missing provider settings", "Set env with the provider settings CostGraph needs to read billing data.")
		return
	}
	tenantID, err := r.resolveTenant(ctx, plan.TenantID)
	if err != nil {
		resp.Diagnostics.AddError("Could not determine the tenant", err.Error())
		return
	}
	env := map[string]string{}
	resp.Diagnostics.Append(plan.Env.ElementsAs(ctx, &env, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	connected, err := r.client.ConnectFocusPullIntegration(ctx, costgraph.FocusPullConnectRequest{
		Provider:          plan.Provider.ValueString(),
		TenantId:          tenantID,
		ProviderAccountID: optionalString(plan.ProviderAccountID),
		SubAccountID:      optionalString(plan.SubAccountID),
		DisplayName:       optionalString(plan.DisplayName),
		Env:               env,
	})
	if err != nil {
		resp.Diagnostics.AddError("Could not connect FOCUS pull integration", err.Error())
		return
	}
	id, err := r.resolveConnectionID(ctx, connected.ConnectionID)
	if err != nil {
		// The connection exists but its internal UUID is not visible to this API
		// key, so it cannot be deleted here. Name it so the operator can remove it.
		resp.Diagnostics.AddError(
			"Could not resolve the new connection",
			fmt.Sprintf("CostGraph created connection %s but it is not visible to this API key, so Terraform cannot manage it. Remove it in CostGraph before retrying: %s", connected.ConnectionID, err),
		)
		return
	}
	connection, err := r.client.GetConnection(ctx, id)
	if err != nil {
		// Roll back so a failed readback does not leave an unmanaged connection.
		if deleteErr := r.client.DeleteConnection(ctx, id); deleteErr != nil {
			resp.Diagnostics.AddError(
				"Could not read the new FOCUS connection",
				fmt.Sprintf("CostGraph created connection %s but reading it back failed, and removing it also failed. Remove it in CostGraph before retrying: %s (read: %s)", id, deleteErr, err),
			)
			return
		}
		resp.Diagnostics.AddError("Could not read the new FOCUS connection", fmt.Sprintf("CostGraph created connection %s but reading it back failed; it was removed again. %s", id, err))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, pullIntegrationState(connection, plan.Env))...)
}

func (r *focusPullIntegrationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state focusPullIntegrationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	connection, err := r.client.GetConnection(ctx, state.ID.ValueString())
	if isNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Could not read FOCUS connection", err.Error())
		return
	}
	if connection.IngestMode != "pull" {
		resp.Diagnostics.AddError("Connection is not a pull connection", "This resource can manage only a connection whose ingest_mode is pull.")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, pullIntegrationState(connection, state.Env))...)
}

func (r *focusPullIntegrationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state focusPullIntegrationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !plan.DisplayName.IsUnknown() && !plan.DisplayName.IsNull() && plan.DisplayName.ValueString() != state.DisplayName.ValueString() {
		if err := r.client.RenameConnection(ctx, plan.ID.ValueString(), plan.DisplayName.ValueString()); err != nil {
			resp.Diagnostics.AddError("Could not rename FOCUS connection", err.Error())
			return
		}
	}
	connection, err := r.client.GetConnection(ctx, plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Could not read updated FOCUS connection", err.Error())
		return
	}
	// A non-null env change replaces the connection, so Update only sees env
	// unchanged or removed. Record the planned value so removing env clears it
	// from state instead of leaving a permanent diff.
	resp.Diagnostics.Append(resp.State.Set(ctx, pullIntegrationState(connection, plan.Env))...)
}

func (r *focusPullIntegrationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state focusPullIntegrationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteConnection(ctx, state.ID.ValueString()); err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Could not disconnect FOCUS connection", err.Error())
	}
}

func (r *focusPullIntegrationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// pullIntegrationState builds state from the API connection. The API never
// returns credentials, so env is carried over from the plan or prior state.
func pullIntegrationState(connection *costgraph.Connection, env types.Map) focusPullIntegrationModel {
	return focusPullIntegrationModel{
		ID: types.StringValue(connection.ID), ConnectionID: types.StringValue(connection.ConnectionID),
		Provider: types.StringValue(connection.Provider), ProviderAccountID: types.StringValue(connection.ProviderAccountID),
		TenantID: types.StringValue(connection.TenantID), DisplayName: types.StringValue(connection.DisplayName),
		SubAccountID: subAccountFrom(connection.ProviderAccountID), Env: env,
	}
}

// subAccountFrom reads the project scope the API folded into the billing
// account identifier, so state matches what the API stored.
func subAccountFrom(providerAccountID string) types.String {
	_, scope := splitScopedAccount(providerAccountID)
	if scope == "" {
		return types.StringNull()
	}
	return types.StringValue(scope)
}

func splitScopedAccount(account string) (string, string) {
	for i := 0; i < len(account); i++ {
		if account[i] == '#' {
			return account[:i], account[i+1:]
		}
	}
	return account, ""
}

// resolveTenant returns the configured tenant, or the API key's tenant when the
// key has exactly one. The connect endpoint requires an explicit tenant.
func (r *focusPullIntegrationResource) resolveTenant(ctx context.Context, configured types.String) (string, error) {
	if !configured.IsNull() && !configured.IsUnknown() && configured.ValueString() != "" {
		return configured.ValueString(), nil
	}
	identity, err := r.client.CurrentIdentity(ctx)
	if err != nil {
		return "", err
	}
	switch len(identity.Tenants) {
	case 0:
		return "", fmt.Errorf("the API key has no tenant; set tenant_id explicitly")
	case 1:
		return identity.Tenants[0].ID, nil
	default:
		return "", fmt.Errorf("the API key has %d tenants; set tenant_id explicitly", len(identity.Tenants))
	}
}

// resolveConnectionID maps the public fpc_ identifier the connect endpoint
// returns to the internal UUID the management endpoints require.
func (r *focusPullIntegrationResource) resolveConnectionID(ctx context.Context, publicID string) (string, error) {
	connections, err := r.client.ListConnections(ctx)
	if err != nil {
		return "", err
	}
	for _, connection := range connections {
		if connection.ConnectionID == publicID {
			return connection.ID, nil
		}
	}
	return "", fmt.Errorf("connection %s is not visible to this API key", publicID)
}

func optionalString(value types.String) *string {
	if value.IsNull() || value.IsUnknown() || value.ValueString() == "" {
		return nil
	}
	text := value.ValueString()
	return &text
}
