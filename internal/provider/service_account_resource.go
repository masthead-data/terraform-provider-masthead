package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	masthead "github.com/masthead-data/terraform-provider-masthead/internal/client"
)

// Ensure provider defined types fully satisfy framework interfaces
var (
	_ resource.Resource                = &ServiceAccountResource{}
	_ resource.ResourceWithImportState = &ServiceAccountResource{}
)

func NewServiceAccountResource() resource.Resource {
	return &ServiceAccountResource{}
}

// ServiceAccountResource defines the resource implementation.
type ServiceAccountResource struct {
	client *masthead.Client
}

type ServiceAccountResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Email       types.String `tfsdk:"email"`
	Description types.String `tfsdk:"description"`
	ReadOnly    types.Bool   `tfsdk:"read_only"`
	Enabled     types.Bool   `tfsdk:"enabled"`
}

func (r *ServiceAccountResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_account"
}

func (r *ServiceAccountResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Registers a Google Cloud service account that can use the Masthead MCP server, for example from a scheduled job. " +
			"See [how a service account signs in](https://docs.mastheadata.com/developer/authentication#headless-service-accounts).\n\n" +
			"When you disable or remove a service account, or make it read-only, a token it already has keeps its access for up to 1 hour.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "ID of the registration",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"email": schema.StringAttribute{
				MarkdownDescription: "Email of the service account, in the form `name@project-id.iam.gserviceaccount.com`. " +
					"Its project must be connected to Masthead. Changing the email registers a new service account.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "What the service account is for, up to 100 characters",
				Optional:            true,
			},
			"read_only": schema.BoolAttribute{
				MarkdownDescription: "Whether the service account can only read. Set to `false` to also let it make changes, such as updating incidents and table priorities. Default `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the service account can sign in. Default `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
		},
	}
}

func (r *ServiceAccountResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*masthead.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *masthead.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

func (r *ServiceAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ServiceAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := r.client.CreateServiceAccount(masthead.ServiceAccountCreateRequest{
		Email:       plan.Email.ValueString(),
		Description: plan.Description.ValueStringPointer(),
		ReadOnly:    plan.ReadOnly.ValueBool(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create service account, got error: %s", err))
		return
	}

	// The API registers service accounts enabled; disable right away when the config says so.
	if !plan.Enabled.ValueBool() {
		disabled, err := r.client.UpdateServiceAccount(account.ID, updateRequest(plan))
		if err != nil {
			// keep the account in state (tainted) so the next apply replaces it instead of failing as already registered
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Registered service account %s but couldn't disable it: %s", account.Email, err))
		} else {
			account = disabled
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, toServiceAccountModel(account))...)
}

func (r *ServiceAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ServiceAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	accounts, err := r.client.ListServiceAccounts()
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read service accounts, got error: %s", err))
		return
	}

	for i := range accounts {
		if accounts[i].Email == state.Email.ValueString() {
			resp.Diagnostics.Append(resp.State.Set(ctx, toServiceAccountModel(&accounts[i]))...)
			return
		}
	}

	resp.State.RemoveResource(ctx) // removed outside Terraform: plan a re-create
}

func (r *ServiceAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ServiceAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := r.client.UpdateServiceAccount(plan.ID.ValueString(), updateRequest(plan))
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update service account, got error: %s", err))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, toServiceAccountModel(account))...)
}

func (r *ServiceAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ServiceAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.DeleteServiceAccount(state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete service account, got error: %s", err))
	}
}

func (r *ServiceAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("email"), req, resp)
}

func updateRequest(plan ServiceAccountResourceModel) masthead.ServiceAccountUpdateRequest {
	return masthead.ServiceAccountUpdateRequest{
		Description: plan.Description.ValueStringPointer(),
		ReadOnly:    plan.ReadOnly.ValueBool(),
		Enabled:     plan.Enabled.ValueBool(),
	}
}

func toServiceAccountModel(account *masthead.ServiceAccount) *ServiceAccountResourceModel {
	return &ServiceAccountResourceModel{
		ID:          types.StringValue(account.ID),
		Email:       types.StringValue(account.Email),
		Description: types.StringPointerValue(account.Description),
		ReadOnly:    types.BoolValue(account.ReadOnly),
		Enabled:     types.BoolValue(account.Enabled),
	}
}
