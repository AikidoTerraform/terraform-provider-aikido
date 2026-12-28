package resources

import (
	"context"
	"fmt"
	"strconv"

	"github.com/AikidoTerraform/terraform-provider-aikido/internal/client"
	"github.com/AikidoTerraform/terraform-provider-aikido/internal/teams"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &parentTeamResource{}
	_ resource.ResourceWithImportState = &parentTeamResource{}
	_ resource.ResourceWithConfigure   = &parentTeamResource{}
)

func NewParentTeamResource() resource.Resource {
	return &parentTeamResource{}
}

type parentTeamResource struct {
	client *client.Client
}

type parentTeamModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	ChildTeamIDs types.Set    `tfsdk:"child_team_ids"`
	Active       types.Bool   `tfsdk:"active"`
}

func (r *parentTeamResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_parent_team"
}

func (r *parentTeamResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Manages a parent team and its child teams. Parent teams must be enabled for the workspace by Aikido Support. " +
			"The API client needs the teams:read and teams:write scopes, and the API must return parent-team hierarchy fields. " +
			"Resources are inherited from child teams; manage resource links on the children, not on the parent. " +
			"Manage parent-team members separately with aikido_team_user; memberships are not inherited. " +
			"GitHub parent/child relationships are not synced into Aikido. Deleting a parent team does not delete its child teams.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Aikido parent team ID.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the parent team.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"child_team_ids": schema.SetAttribute{
				Required:    true,
				ElementType: types.Int64Type,
				Description: "Numeric Aikido IDs of the directly linked child teams, including teams imported from a Git provider. " +
					"This set is authoritative: omitted teams are unlinked on apply. Set to [] to unlink every child team. " +
					"All IDs must be positive and belong to teams in this workspace.",
				Validators: []validator.Set{
					setvalidator.ValueInt64sAre(int64validator.AtLeast(1)),
				},
			},
			"active": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the parent team is currently active in Aikido.",
			},
		},
	}
}

func (r *parentTeamResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	apiClient, ok := request.ProviderData.(*client.Client)
	if !ok {
		response.Diagnostics.AddError("Unexpected provider data type", fmt.Sprintf("Expected *client.Client, got %T. This is a provider bug.", request.ProviderData))
		return
	}
	r.client = apiClient
}

func (r *parentTeamResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var planned parentTeamModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &planned)...)
	if response.Diagnostics.HasError() {
		return
	}

	childTeamIDs, diagnostics := parentTeamChildIDs(ctx, planned.ChildTeamIDs)
	response.Diagnostics.Append(diagnostics...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(r.validateChildTeams(ctx, 0, childTeamIDs)...)
	if response.Diagnostics.HasError() {
		return
	}

	id, err := teams.CreateParentTeam(ctx, r.client, planned.Name.ValueString(), childTeamIDs)
	if err != nil {
		response.Diagnostics.AddError("Error creating parent team", err.Error())
		return
	}

	// Keep the created parent tracked even if read-back fails.
	planned.ID = types.StringValue(strconv.FormatInt(id, 10))
	planned.Active = types.BoolNull()
	state, readDiagnostics := r.readParentTeamBack(ctx, id, planned, planned)
	response.Diagnostics.Append(readDiagnostics...)
	response.Diagnostics.Append(response.State.Set(ctx, state)...)
}

func (r *parentTeamResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state parentTeamModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	id, err := parseParentTeamID(state.ID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Error reading parent team", err.Error())
		return
	}

	team, err := teams.ByID(ctx, r.client, id)
	if err != nil {
		if client.NotInList(err) {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.AddError("Error reading parent team", err.Error())
		return
	}
	response.Diagnostics.Append(parentTeamGuardDiagnostics(team)...)
	if response.Diagnostics.HasError() {
		return
	}

	state, diagnostics := parentTeamModelFromAPI(ctx, team)
	response.Diagnostics.Append(diagnostics...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, state)...)
}

func (r *parentTeamResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var planned parentTeamModel
	var priorState parentTeamModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &planned)...)
	response.Diagnostics.Append(request.State.Get(ctx, &priorState)...)
	if response.Diagnostics.HasError() {
		return
	}
	id, err := parseParentTeamID(planned.ID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Error updating parent team", err.Error())
		return
	}
	childTeamIDs, diagnostics := parentTeamChildIDs(ctx, planned.ChildTeamIDs)
	response.Diagnostics.Append(diagnostics...)
	if response.Diagnostics.HasError() {
		return
	}

	team, err := teams.ByID(ctx, r.client, id)
	if err != nil {
		response.Diagnostics.AddError("Error updating parent team", err.Error())
		return
	}
	response.Diagnostics.Append(parentTeamGuardDiagnostics(team)...)
	response.Diagnostics.Append(r.validateChildTeams(ctx, id, childTeamIDs)...)
	if response.Diagnostics.HasError() {
		return
	}

	currentChildIDs, conversionDiagnostics := types.SetValueFrom(ctx, types.Int64Type, team.ChildTeamIDs)
	response.Diagnostics.Append(conversionDiagnostics...)
	if response.Diagnostics.HasError() {
		return
	}
	if team.Name != planned.Name.ValueString() {
		if err := teams.Update(ctx, r.client, id, planned.Name.ValueString(), nil); err != nil {
			response.Diagnostics.AddError("Error renaming parent team", err.Error())
			state, readDiagnostics := r.readParentTeamBack(ctx, id, planned, priorState)
			response.Diagnostics.Append(readDiagnostics...)
			response.Diagnostics.Append(response.State.Set(ctx, state)...)
			return
		}
	}
	if !currentChildIDs.Equal(planned.ChildTeamIDs) {
		if err := teams.UpdateChildTeams(ctx, r.client, id, childTeamIDs); err != nil {
			response.Diagnostics.AddError("Error updating child teams", err.Error())
			state, readDiagnostics := r.readParentTeamBack(ctx, id, planned, priorState)
			response.Diagnostics.Append(readDiagnostics...)
			response.Diagnostics.Append(response.State.Set(ctx, state)...)
			return
		}
	}

	state, readDiagnostics := r.readParentTeamBack(ctx, id, planned, priorState)
	response.Diagnostics.Append(readDiagnostics...)
	response.Diagnostics.Append(response.State.Set(ctx, state)...)
}

func (r *parentTeamResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state parentTeamModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	id, err := parseParentTeamID(state.ID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Error deleting parent team", err.Error())
		return
	}
	team, err := teams.ByID(ctx, r.client, id)
	if err != nil {
		if client.NotInList(err) {
			return
		}
		response.Diagnostics.AddError("Error deleting parent team", err.Error())
		return
	}
	response.Diagnostics.Append(parentTeamGuardDiagnostics(team)...)
	if response.Diagnostics.HasError() {
		return
	}
	if err := teams.Delete(ctx, r.client, id); err != nil && !client.NotFound(err) {
		response.Diagnostics.AddError("Error deleting parent team", err.Error())
	}
}

func (r *parentTeamResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	if _, err := parseParentTeamID(request.ID); err != nil {
		response.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *parentTeamResource) readParentTeamBack(ctx context.Context, id int64, planned, fallback parentTeamModel) (parentTeamModel, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	team, err := teams.ByID(ctx, r.client, id)
	if err != nil {
		diagnostics.AddError("Error reading parent team back", err.Error())
		return fallback, diagnostics
	}
	diagnostics.Append(parentTeamGuardDiagnostics(team)...)
	if diagnostics.HasError() {
		return fallback, diagnostics
	}
	state, conversionDiagnostics := parentTeamModelFromAPI(ctx, team)
	diagnostics.Append(conversionDiagnostics...)
	if diagnostics.HasError() {
		return fallback, diagnostics
	}
	if !state.Name.Equal(planned.Name) || !state.ChildTeamIDs.Equal(planned.ChildTeamIDs) {
		diagnostics.AddError("Parent team does not match the plan", "The API stored a different name or child-team set. "+
			"The actual values have been saved to state. Check that all child teams still exist and run terraform plan before retrying.")
	}
	return state, diagnostics
}

func (r *parentTeamResource) validateChildTeams(ctx context.Context, parentTeamID int64, childTeamIDs []int64) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	allTeams, err := teams.All(ctx, r.client)
	if err != nil {
		diagnostics.AddError("Error validating child teams", err.Error())
		return diagnostics
	}
	byID := make(map[int64]struct{}, len(allTeams))
	for _, team := range allTeams {
		if team.IsParentTeam == nil || team.ChildTeamIDs == nil {
			diagnostics.AddError("Parent-team data unavailable", parentTeamDataUnavailable)
			return diagnostics
		}
		byID[team.ID] = struct{}{}
	}
	for _, id := range childTeamIDs {
		if id == parentTeamID {
			diagnostics.AddAttributeError(path.Root("child_team_ids"), "Invalid child team", "A parent team cannot be its own child.")
			continue
		}
		if _, exists := byID[id]; !exists {
			diagnostics.AddAttributeError(path.Root("child_team_ids"), "Child team not found", fmt.Sprintf("Team %d does not exist in this workspace. No changes were sent to the API.", id))
		}
	}
	return diagnostics
}

const parentTeamDataUnavailable = "The teams API did not return is_parent_team and child_team_ids. " +
	"Parent-team management requires an API version that exposes both fields. Contact Aikido Support before retrying."

func parentTeamGuardDiagnostics(team teams.Team) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if team.IsParentTeam == nil || team.ChildTeamIDs == nil {
		diagnostics.AddError("Parent-team data unavailable", parentTeamDataUnavailable)
		return diagnostics
	}
	if !*team.IsParentTeam {
		diagnostics.AddError("Team is not a parent team", fmt.Sprintf("Team %q (ID %d) is an ordinary team. Use aikido_team instead.", team.Name, team.ID))
	}
	if teams.IsImported(team) {
		diagnostics.AddError("Team is managed by an external source", "Use an Aikido-created parent team and link imported teams as its children.")
	}
	return diagnostics
}

func parentTeamChildIDs(ctx context.Context, value types.Set) ([]int64, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if value.IsNull() || value.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("child_team_ids"), "Invalid child teams", "The complete child-team set must be known before applying. Use [] for no children.")
		return nil, diagnostics
	}
	var elements []types.Int64
	diagnostics.Append(value.ElementsAs(ctx, &elements, false)...)
	if diagnostics.HasError() {
		return nil, diagnostics
	}
	ids := make([]int64, 0, len(elements))
	for _, element := range elements {
		if element.IsNull() || element.IsUnknown() || element.ValueInt64() <= 0 {
			diagnostics.AddAttributeError(path.Root("child_team_ids"), "Invalid child team ID", "Every child-team ID must be a known, non-null positive integer.")
			continue
		}
		ids = append(ids, element.ValueInt64())
	}
	return ids, diagnostics
}

func parseParentTeamID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid parent team ID %q: expected a positive integer", value)
	}
	return id, nil
}

func parentTeamModelFromAPI(ctx context.Context, team teams.Team) (parentTeamModel, diag.Diagnostics) {
	childTeamIDs, diagnostics := types.SetValueFrom(ctx, types.Int64Type, team.ChildTeamIDs)
	return parentTeamModel{
		ID:           types.StringValue(strconv.FormatInt(team.ID, 10)),
		Name:         types.StringValue(team.Name),
		ChildTeamIDs: childTeamIDs,
		Active:       types.BoolValue(team.Active),
	}, diagnostics
}
