package resources

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/AikidoTerraform/terraform-provider-aikido/internal/client"
	"github.com/AikidoTerraform/terraform-provider-aikido/internal/clouds"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ resource.Resource                = &GCPCloudResource{}
	_ resource.ResourceWithImportState = &GCPCloudResource{}
	_ resource.ResourceWithConfigure   = &GCPCloudResource{}
)

func NewGCPCloudResource() resource.Resource {
	return &GCPCloudResource{}
}

type GCPCloudResource struct {
	client *client.Client
}

type GCPCloudModel struct {
	ID            types.String `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	ProjectID     types.String `tfsdk:"project_id"`
	AccessKey     types.String `tfsdk:"access_key"`
	Environment   types.String `tfsdk:"environment"`
	Organization  types.Object `tfsdk:"organization"`
	ExternalID    types.String `tfsdk:"external_id"`
	LastScannedAt types.Int64  `tfsdk:"last_scanned_at"`
}

type GCPOrganizationModel struct {
	IsManagementAccount  types.Bool   `tfsdk:"is_management_account"`
	OrganizationID       types.String `tfsdk:"organization_id"`
	IncludedFolders      types.List   `tfsdk:"included_folders"`
	ExcludedFolders      types.List   `tfsdk:"excluded_folders"`
	ExcludedProjects     types.List   `tfsdk:"excluded_projects"`
	ContainerScanEnabled types.Bool   `tfsdk:"container_scan_enabled"`
	VMScanEnabled        types.Bool   `tfsdk:"vm_scan_enabled"`
}

func (r *GCPCloudResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_gcp_cloud"
}

func (r *GCPCloudResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	empty := listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{}))
	resp.Schema = schema.Schema{
		Description: "Connects a GCP project or organization management project to Aikido.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Aikido cloud ID.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Display name for this cloud connection.",
			},
			"project_id": schema.StringAttribute{
				Required:    true,
				Description: "GCP project ID used for scanning. Changing it forces replacement.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"access_key": schema.StringAttribute{
				Required:    true,
				Sensitive:   true,
				Description: "GCP service account key or Workload Identity Federation configuration. The API does not return this value; it is stored in Terraform state.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIf(
						clouds.CloudCredentialsRequiresReplaceWhenOrganization,
						"organization access key",
						"Changing the access key on an organization-linked cloud forces replacement.",
					),
				},
			},
			},
			"environment": schema.StringAttribute{
				Required:    true,
				Description: "Environment purpose used for severity weighting: production, staging, development, or mixed.",
				Validators: []validator.String{
					stringvalidator.OneOf(clouds.SupportedEnvironments...),
				},
			},
			"organization": schema.SingleNestedAttribute{
				Optional:    true,
				Description: "GCP organization sync configuration. Adding or removing this block forces replacement. Sync scopes are updatable; scan flags are create-only.",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplaceIf(
						func(_ context.Context, req planmodifier.ObjectRequest, resp *objectplanmodifier.RequiresReplaceIfFuncResponse) {
							resp.RequiresReplace = req.StateValue.IsNull() != req.PlanValue.IsNull()
						},
						"organization presence",
						"Adding or removing organization forces replacement.",
					),
				},
				Attributes: map[string]schema.Attribute{
					"is_management_account": schema.BoolAttribute{
						Computed:    true,
						Description: "True for a connected GCP management account.",
					},
					"organization_id": schema.StringAttribute{
						Required:    true,
						Description: "GCP organization ID. Changing it forces replacement.",
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.RequiresReplace(),
						},
					},
					"included_folders": schema.ListAttribute{
						Optional:    true,
						Computed:    true,
						Default:     empty,
						ElementType: types.StringType,
						Description: "Folder IDs to sync. An empty list means the full organization scope.",
					},
					"excluded_folders": schema.ListAttribute{
						Optional:    true,
						Computed:    true,
						Default:     empty,
						ElementType: types.StringType,
						Description: "Folder IDs excluded from organization sync. Defaults to an empty list.",
					},
					"excluded_projects": schema.ListAttribute{
						Optional:    true,
						Computed:    true,
						Default:     empty,
						ElementType: types.StringType,
						Description: "Project IDs excluded from organization sync. Defaults to an empty list.",
					},
					"container_scan_enabled": schema.BoolAttribute{
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
						Description: "Enable organization-wide Artifact Registry scanning. Defaults to false. Changing it forces replacement.",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.RequiresReplace(),
						},
					},
					"vm_scan_enabled": schema.BoolAttribute{
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
						Description: "Enable organization-wide VM scanning. Defaults to false. Changing it forces replacement.",
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.RequiresReplace(),
						},
					},
				},
			},
			"external_id": schema.StringAttribute{
				Computed:    true,
				Description: "GCP project ID returned by Aikido.",
			},
			"last_scanned_at": schema.Int64Attribute{
				Computed:    true,
				Description: "Unix timestamp of the last scan, or -1 when no scan has completed.",
			},
		},
	}
}

func (r *GCPCloudResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data type", fmt.Sprintf("Expected *client.Client, got %T. This is a provider bug.", req.ProviderData))

		return
	}

	r.client = c
}

func (r *GCPCloudResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var p GCPCloudModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &p)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var id int64
	var err error

	if p.Organization.IsNull() || p.Organization.IsUnknown() {
		id, err = clouds.CreateGCP(ctx, r.client, clouds.CreateGCPInput{
			Name:        p.Name.ValueString(),
			ProjectID:   p.ProjectID.ValueString(),
			AccessKey:   p.AccessKey.ValueString(),
			Environment: p.Environment.ValueString(),
		})
	} else {
		var in clouds.CreateGCPOrganizationInput
		in, resp.Diagnostics = createGCPOrganizationInput(ctx, p)

		if resp.Diagnostics.HasError() {
			return
		}

		id, err = clouds.CreateGCPOrganization(ctx, r.client, in)
	}

	if err != nil {
		resp.Diagnostics.AddError("Error creating GCP cloud", err.Error())
		return
	}

	state, d := r.readBack(ctx, id, p)
	resp.Diagnostics.Append(d...)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *GCPCloudResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var prior GCPCloudModel

	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := clouds.ParseCloudID(prior.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading GCP cloud", err.Error())
		return
	}

	c, err := clouds.ByID(ctx, r.client, id)
	if err != nil {
		if client.NotInList(err) {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("Error reading GCP cloud", err.Error())
		return
	}

	state, d := gcpCloudModelFromAPI(ctx, c)
	resp.Diagnostics.Append(d...)

	if resp.Diagnostics.HasError() {
		return
	}

	preserveGCPWriteOnlyState(&state, prior)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *GCPCloudResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var p, prior GCPCloudModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &p)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)

	if resp.Diagnostics.HasError() {
		return
	}

	id, err := clouds.ParseCloudID(p.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error updating GCP cloud", err.Error())
		return
	}

	if err = clouds.Update(ctx, r.client, id, clouds.UpdateCloudInput{
		Name:        p.Name.ValueString(),
		Environment: p.Environment.ValueString(),
	}); err != nil {
		resp.Diagnostics.AddError("Error updating GCP cloud", err.Error())
		return
	}

	if !p.AccessKey.Equal(prior.AccessKey) {
		if err = clouds.UpdateGCPCloudCredentials(ctx, r.client, id, clouds.UpdateGCPCloudCredentialsInput{
			AccessKey: p.AccessKey.ValueString(),
		}); err != nil {
			resp.Diagnostics.AddError("Error updating GCP cloud credentials", err.Error())
			return
		}
	}

	if !p.Organization.IsNull() {
		in, d := updateGCPOrganizationInput(ctx, p)
		resp.Diagnostics.Append(d...)

		if resp.Diagnostics.HasError() {
			return
		}

		if err = clouds.UpdateOrganization(ctx, r.client, id, in); err != nil {
			resp.Diagnostics.AddError("Error updating GCP cloud organization", err.Error())
			return
		}
	}

	state, d := r.readBack(ctx, id, p)
	resp.Diagnostics.Append(d...)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *GCPCloudResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var prior GCPCloudModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)

	if resp.Diagnostics.HasError() {
		return
	}

	id, err := clouds.ParseCloudID(prior.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error deleting GCP cloud", err.Error())
		return
	}

	if err = clouds.Delete(ctx, r.client, id); err != nil && !client.NotFound(err) {
		resp.Diagnostics.AddError("Error deleting GCP cloud", err.Error())
	}
}

func (r *GCPCloudResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *GCPCloudResource) readBack(ctx context.Context, id int64, planned GCPCloudModel) (GCPCloudModel, diag.Diagnostics) {
	fallback := planned
	fallback.ID = types.StringValue(strconv.FormatInt(id, 10))
	fallback.ExternalID = types.StringNull()
	fallback.LastScannedAt = types.Int64Null()
	c, err := clouds.ByID(ctx, r.client, id)

	if err != nil {
		var d diag.Diagnostics
		d.AddError("Error reading GCP cloud back", err.Error())

		return fallback, d
	}

	state, d := gcpCloudModelFromAPI(ctx, c)
	if d.HasError() {
		return fallback, d
	}

	preserveGCPWriteOnlyState(&state, planned)
	return state, d
}
func gcpOrganizationAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"is_management_account":  types.BoolType,
		"organization_id":        types.StringType,
		"included_folders":       types.ListType{ElemType: types.StringType},
		"excluded_folders":       types.ListType{ElemType: types.StringType},
		"excluded_projects":      types.ListType{ElemType: types.StringType},
		"container_scan_enabled": types.BoolType,
		"vm_scan_enabled":        types.BoolType,
	}
}

func listValues(ctx context.Context, l types.List) ([]string, diag.Diagnostics) {
	if l.IsNull() || l.IsUnknown() {
		return nil, nil
	}

	var v []string

	return v, l.ElementsAs(ctx, &v, false)
}
func createGCPOrganizationInput(ctx context.Context, p GCPCloudModel) (clouds.CreateGCPOrganizationInput, diag.Diagnostics) {
	var o GCPOrganizationModel

	d := p.Organization.As(ctx, &o, basetypes.ObjectAsOptions{})
	if d.HasError() {
		return clouds.CreateGCPOrganizationInput{}, d
	}

	included, x := listValues(ctx, o.IncludedFolders)
	d.Append(x...)

	excludedFolders, x := listValues(ctx, o.ExcludedFolders)
	d.Append(x...)

	excludedProjects, x := listValues(ctx, o.ExcludedProjects)
	d.Append(x...)

	return clouds.CreateGCPOrganizationInput{
		Name:        p.Name.ValueString(),
		ProjectID:   p.ProjectID.ValueString(),
		AccessKey:   p.AccessKey.ValueString(),
		Environment: p.Environment.ValueString(),
		OrganizationConfig: clouds.GCPOrganizationConfig{
			OrganizationID:       o.OrganizationID.ValueString(),
			IncludedFolders:      strings.Join(included, ","),
			ExcludedFolders:      strings.Join(excludedFolders, ","),
			ExcludedProjects:     strings.Join(excludedProjects, ","),
			ContainerScanEnabled: o.ContainerScanEnabled.ValueBool(),
			VMScanEnabled:        o.VMScanEnabled.ValueBool(),
		},
	}, d
}

func updateGCPOrganizationInput(ctx context.Context, p GCPCloudModel) (clouds.UpdateCloudOrganizationInput, diag.Diagnostics) {
	var o GCPOrganizationModel

	d := p.Organization.As(ctx, &o, basetypes.ObjectAsOptions{})
	if d.HasError() {
		return clouds.UpdateCloudOrganizationInput{}, d
	}

	included, x := listValues(ctx, o.IncludedFolders)
	d.Append(x...)

	folders, x := listValues(ctx, o.ExcludedFolders)
	d.Append(x...)

	projects, x := listValues(ctx, o.ExcludedProjects)
	d.Append(x...)

	return clouds.UpdateCloudOrganizationInput{
		SyncedUnitIDs:    strings.Join(clouds.GCPAddPrefix(included, "folders/"), ","),
		ExcludedFolders:  strings.Join(clouds.GCPAddPrefix(folders, "folders/"), ","),
		ExcludedAccounts: strings.Join(clouds.GCPAddPrefix(projects, "projects/"), ","),
	}, d
}

func gcpCloudModelFromAPI(ctx context.Context, c clouds.Cloud) (GCPCloudModel, diag.Diagnostics) {
	var d diag.Diagnostics

	if c.Provider != clouds.ProviderGCP || c.GCP == nil {
		d.AddError("Cloud is not a GCP cloud", fmt.Sprintf("Cloud %d has provider %q; aikido_gcp_cloud requires GCP details.", c.ID, c.Provider))
		return GCPCloudModel{}, d
	}

	s := GCPCloudModel{
		ID:            types.StringValue(strconv.FormatInt(c.ID, 10)),
		Name:          types.StringValue(c.Name),
		ProjectID:     types.StringValue(c.ExternalID),
		AccessKey:     types.StringNull(),
		Environment:   types.StringValue(c.Environment),
		ExternalID:    types.StringValue(c.ExternalID),
		LastScannedAt: types.Int64Value(c.LastScannedAt),
		Organization:  types.ObjectNull(gcpOrganizationAttributeTypes()),
	}

	if !c.GCP.IsManagementAccount {
		return s, d
	}

	if c.GCP.Organization == nil {
		d.AddError("Missing GCP organization details", fmt.Sprintf("Cloud %d is a management account but the API returned no organization.", c.ID))
		return s, d
	}

	o := c.GCP.Organization
	included := clouds.GCPOrganizationFolderIDs(o.SyncedUnitIDs, o.OrganizationID)

	i, x := types.ListValueFrom(ctx, types.StringType, included)
	d.Append(x...)

	f, x := types.ListValueFrom(ctx, types.StringType, clouds.GCPIDsWithPrefix(o.ExcludedFolders, "folders/"))
	d.Append(x...)

	p, x := types.ListValueFrom(ctx, types.StringType, clouds.GCPIDsWithPrefix(o.ExcludedAccounts, "projects/"))
	d.Append(x...)

	s.Organization, x = types.ObjectValueFrom(ctx, gcpOrganizationAttributeTypes(), GCPOrganizationModel{
		IsManagementAccount:  types.BoolValue(true),
		OrganizationID:       types.StringValue(o.OrganizationID),
		IncludedFolders:      i,
		ExcludedFolders:      f,
		ExcludedProjects:     p,
		ContainerScanEnabled: types.BoolValue(o.ContainerScanEnabled),
		VMScanEnabled:        types.BoolValue(o.VMScanEnabled),
	})

	d.Append(x...)
	return s, d
}

func preserveGCPWriteOnlyState(s *GCPCloudModel, prior GCPCloudModel) {
	s.AccessKey = prior.AccessKey
}