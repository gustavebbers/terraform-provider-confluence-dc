package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/gustavebbers/terraform-provider-confluence-dc/internal/client"
)

var _ resource.Resource = &groupMemberResource{}
var _ resource.ResourceWithConfigure = &groupMemberResource{}
var _ resource.ResourceWithImportState = &groupMemberResource{}

// NewGroupMemberResource instantiates the confluencedc_group_member resource.
func NewGroupMemberResource() resource.Resource {
	return &groupMemberResource{}
}

type groupMemberResource struct {
	client *client.Client
}

type groupMemberResourceModel struct {
	ID        types.String `tfsdk:"id"`
	GroupName types.String `tfsdk:"group_name"`
	Username  types.String `tfsdk:"username"`
}

func (r *groupMemberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_group_member"
}

func (r *groupMemberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a single user's membership in a Confluence group. This resource is " +
			"non-authoritative: it only adds and removes the one user it manages and leaves all other " +
			"members of the group untouched. Both the user and the group must already exist. Membership " +
			"changes delegate to Confluence's configured user directory; if that directory is read-only, " +
			"create/delete operations fail with the error Confluence's API returns.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Composite ID in the form `<group_name>/<username>`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"group_name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the group. Changing this forces a new resource to be created.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"username": schema.StringAttribute{
				Required:    true,
				Description: "The username of the user to add to the group. Changing this forces a new resource to be created.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *groupMemberResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *groupMemberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan groupMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	groupName, username := plan.GroupName.ValueString(), plan.Username.ValueString()
	if err := r.client.AddUserToGroup(ctx, username, groupName); err != nil {
		resp.Diagnostics.AddError(
			"Unable to Add User to Confluence Group",
			fmt.Sprintf("Could not add user %q to group %q: %s", username, groupName, err),
		)
		return
	}

	plan.ID = types.StringValue(composeGroupMemberID(groupName, username))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *groupMemberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state groupMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	groupName, username := state.GroupName.ValueString(), state.Username.ValueString()
	isMember, err := r.client.IsUserInGroup(ctx, username, groupName)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Unable to Read Confluence Group Membership",
			fmt.Sprintf("Could not check whether user %q is a member of group %q: %s", username, groupName, err),
		)
		return
	}
	if !isMember {
		resp.State.RemoveResource(ctx)
		return
	}

	state.ID = types.StringValue(composeGroupMemberID(groupName, username))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *groupMemberResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"Update Not Supported",
		"confluencedc_group_member does not support in-place updates; changing group_name or username forces replacement.",
	)
}

func (r *groupMemberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state groupMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	groupName, username := state.GroupName.ValueString(), state.Username.ValueString()
	if err := r.client.RemoveUserFromGroup(ctx, username, groupName); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError(
			"Unable to Remove User from Confluence Group",
			fmt.Sprintf("Could not remove user %q from group %q: %s", username, groupName, err),
		)
	}
}

func (r *groupMemberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	groupName, username, err := parseGroupMemberID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("group_name"), groupName)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("username"), username)...)
}

// composeGroupMemberID builds the resource's composite ID. Group names or
// usernames containing "/" are not supported for import
// (parseGroupMemberID cannot unambiguously split them back apart), matching
// the limitation documented for confluencedc_global_permission.
func composeGroupMemberID(groupName, username string) string {
	return groupName + "/" + username
}

func parseGroupMemberID(id string) (groupName, username string, err error) {
	parts := strings.Split(id, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf(
			"expected an ID in the form \"<group_name>/<username>\" with no empty segments, got: %q", id)
	}
	return parts[0], parts[1], nil
}
