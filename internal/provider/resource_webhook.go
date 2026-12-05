package provider

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/gustavebbers/terraform-provider-confluence-dc/internal/client"
)

var _ resource.Resource = &webhookResource{}
var _ resource.ResourceWithConfigure = &webhookResource{}
var _ resource.ResourceWithImportState = &webhookResource{}

// NewWebhookResource instantiates the confluencedc_webhook resource.
func NewWebhookResource() resource.Resource {
	return &webhookResource{}
}

type webhookResource struct {
	client *client.Client
}

type webhookResourceModel struct {
	ID     types.String `tfsdk:"id"`
	Name   types.String `tfsdk:"name"`
	URL    types.String `tfsdk:"url"`
	Events types.Set    `tfsdk:"events"`
	Active types.Bool   `tfsdk:"active"`
	Secret types.String `tfsdk:"secret"`
}

func (r *webhookResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook"
}

func (r *webhookResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Confluence Data Center webhook (requires Confluence 7.7 or later and " +
			"administrator credentials). Confluence never returns a webhook's secret, so the provider " +
			"keeps the configured `secret` in state and cannot detect changes made to it outside " +
			"Terraform; after `terraform import` the secret is unknown and the next apply re-sends it. " +
			"Note that `page_updated` fires when changes to a page are published, not on every edit.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The numeric ID Confluence assigned to the webhook.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the webhook.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"url": schema.StringAttribute{
				Required:    true,
				Description: "The URL Confluence delivers events to.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"events": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "The events that trigger the webhook, for example `page_created`, " +
					"`page_updated` and `page_removed`. Event names are validated by Confluence, not by the provider.",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
				},
			},
			"active": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether the webhook is enabled. Defaults to `true`.",
			},
			"secret": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "Secret used to sign deliveries (HMAC). Confluence does not return it, so " +
					"changes made outside Terraform are not detected. Removing it clears the secret.",
			},
		},
	}
}

func (r *webhookResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	r.client = c
}

// toAPI converts the Terraform model into the client's request type.
func (m *webhookResourceModel) toAPI(ctx context.Context) (*client.Webhook, diag.Diagnostics) {
	var events []string
	diags := m.Events.ElementsAs(ctx, &events, false)

	w := &client.Webhook{
		Name:          m.Name.ValueString(),
		URL:           m.URL.ValueString(),
		Events:        events,
		Active:        m.Active.ValueBool(),
		Configuration: map[string]string{},
	}
	if !m.Secret.IsNull() && !m.Secret.IsUnknown() {
		w.Configuration["secret"] = m.Secret.ValueString()
	}
	return w, diags
}

// fromAPI refreshes the model from Confluence's response. The secret is left
// alone: Confluence never returns it.
func (m *webhookResourceModel) fromAPI(ctx context.Context, w *client.Webhook) diag.Diagnostics {
	m.ID = types.StringValue(strconv.FormatInt(w.ID, 10))
	m.Name = types.StringValue(w.Name)
	m.URL = types.StringValue(w.URL)
	m.Active = types.BoolValue(w.Active)

	events := w.Events
	if events == nil {
		events = []string{}
	}
	set, diags := types.SetValueFrom(ctx, types.StringType, events)
	m.Events = set
	return diags
}

func parseWebhookID(id string) (int64, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("webhook ID must be a positive integer, got %q", id)
	}
	return n, nil
}

func (r *webhookResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan webhookResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	body, diags := plan.toAPI(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	w, err := r.client.CreateWebhook(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Create Confluence Webhook",
			fmt.Sprintf("Could not create webhook %q: %s", plan.Name.ValueString(), err),
		)
		return
	}

	resp.Diagnostics.Append(plan.fromAPI(ctx, w)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *webhookResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state webhookResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := parseWebhookID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Confluence Webhook ID", err.Error())
		return
	}

	w, err := r.client.GetWebhook(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Unable to Read Confluence Webhook",
			fmt.Sprintf("Could not read webhook %d: %s", id, err),
		)
		return
	}

	resp.Diagnostics.Append(state.fromAPI(ctx, w)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *webhookResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state webhookResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := parseWebhookID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Confluence Webhook ID", err.Error())
		return
	}

	body, diags := plan.toAPI(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	w, err := r.client.UpdateWebhook(ctx, id, body)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Update Confluence Webhook",
			fmt.Sprintf("Could not update webhook %d: %s", id, err),
		)
		return
	}

	resp.Diagnostics.Append(plan.fromAPI(ctx, w)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *webhookResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state webhookResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := parseWebhookID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Confluence Webhook ID", err.Error())
		return
	}

	if err := r.client.DeleteWebhook(ctx, id); err != nil {
		resp.Diagnostics.AddError(
			"Unable to Delete Confluence Webhook",
			fmt.Sprintf("Could not delete webhook %d: %s", id, err),
		)
	}
}

func (r *webhookResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := parseWebhookID(req.ID); err != nil {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Expected the numeric Confluence webhook ID: %s", err),
		)
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
