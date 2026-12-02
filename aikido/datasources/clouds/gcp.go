package clouds

import (
	"context"

	"github.com/AikidoTerraform/terraform-provider-aikido/internal/clouds"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type gcpModel struct {
	ProjectID           types.String `tfsdk:"project_id"`
	IsManagementAccount types.Bool   `tfsdk:"is_management_account"`
	Organization        types.Object `tfsdk:"organization"`
}

type gcpOrganizationModel struct {
	OrganizationID       types.String `tfsdk:"organization_id"`
	IncludedFolders      types.List   `tfsdk:"included_folders"`
	ExcludedFolders      types.List   `tfsdk:"excluded_folders"`
	ExcludedProjects     types.List   `tfsdk:"excluded_projects"`
	ContainerScanEnabled types.Bool   `tfsdk:"container_scan_enabled"`
	VMScanEnabled        types.Bool   `tfsdk:"vm_scan_enabled"`
}

func GCPSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Computed:    true,
		Description: "GCP-specific attributes. Null when cloud_provider is not gcp.",
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{
				Computed:    true,
				Description: "GCP project ID.",
			},
			"is_management_account": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether this cloud is an organization management account.",
			},
			"organization": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "GCP Organization sync settings when this cloud is a management account. Null for single-account connections.",
				Attributes: map[string]schema.Attribute{
					"organization_id": schema.StringAttribute{
						Computed:    true,
						Description: "GCP Organizations ID, for example o-1234567890.",
					},
					"included_folders": schema.ListAttribute{
						Computed:    true,
						ElementType: types.StringType,
						Description: "Folder IDs included in organization sync.",
					},
					"excluded_folders": schema.ListAttribute{
						Computed:    true,
						ElementType: types.StringType,
						Description: "Folder IDs excluded from organization sync.",
					},
					"excluded_projects": schema.ListAttribute{
						Computed:    true,
						ElementType: types.StringType,
						Description: "Project IDs excluded from organization sync.",
					},
					"container_scan_enabled": schema.BoolAttribute{
						Computed:    true,
						Description: "Whether organization-wide Artifact Registry scanning is enabled.",
					},
					"vm_scan_enabled": schema.BoolAttribute{
						Computed:    true,
						Description: "Whether organization-wide VM scanning is enabled.",
					},
				},
			},
		},
	}
}

func GCPAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"project_id":            types.StringType,
		"is_management_account": types.BoolType,
		"organization":          types.ObjectType{AttrTypes: gcpOrganizationAttributeTypes()},
	}
}

func gcpOrganizationAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"organization_id":        types.StringType,
		"included_folders":       types.ListType{ElemType: types.StringType},
		"excluded_folders":       types.ListType{ElemType: types.StringType},
		"excluded_projects":      types.ListType{ElemType: types.StringType},
		"container_scan_enabled": types.BoolType,
		"vm_scan_enabled":        types.BoolType,
	}
}

func GCPObjectValue(ctx context.Context, details *clouds.GCPDetails) (types.Object, diag.Diagnostics) {
	if details == nil {
		return types.ObjectNull(GCPAttributeTypes()), nil
	}

	var diagnostics diag.Diagnostics

	model := gcpModel{
		ProjectID:           types.StringValue(details.ProjectID),
		IsManagementAccount: types.BoolValue(details.IsManagementAccount),
		Organization:        types.ObjectNull(gcpOrganizationAttributeTypes()),
	}

	if details.Organization != nil {
		orgObject, orgDiagnostics := gcpOrganizationObjectValue(ctx, *details.Organization)
		diagnostics.Append(orgDiagnostics...)

		if diagnostics.HasError() {
			return types.ObjectNull(GCPAttributeTypes()), diagnostics
		}

		model.Organization = orgObject
	}

	object, objectDiagnostics := types.ObjectValueFrom(ctx, GCPAttributeTypes(), model)
	diagnostics.Append(objectDiagnostics...)

	return object, diagnostics
}

func gcpOrganizationObjectValue(ctx context.Context, org clouds.CloudOrganization) (types.Object, diag.Diagnostics) {
	synced, diagnostics := types.ListValueFrom(ctx, types.StringType, clouds.GCPOrganizationFolderIDs(org.SyncedUnitIDs, org.OrganizationID))

	excludedFolders, excludedFoldersDiagnostics := types.ListValueFrom(ctx, types.StringType, clouds.GCPIDsWithPrefix(org.ExcludedFolders, "folders/"))
	excludedProjects, excludedProjectsDiagnostics := types.ListValueFrom(ctx, types.StringType, clouds.GCPIDsWithPrefix(org.ExcludedAccounts, "projects/"))

	diagnostics.Append(excludedFoldersDiagnostics...)
	diagnostics.Append(excludedProjectsDiagnostics...)

	if diagnostics.HasError() {
		return types.ObjectNull(gcpOrganizationAttributeTypes()), diagnostics
	}

	return types.ObjectValueFrom(ctx, gcpOrganizationAttributeTypes(), gcpOrganizationModel{
		OrganizationID:       types.StringValue(org.OrganizationID),
		IncludedFolders:      synced,
		ExcludedFolders:      excludedFolders,
		ExcludedProjects:     excludedProjects,
		ContainerScanEnabled: types.BoolValue(org.ContainerScanEnabled),
		VMScanEnabled:        types.BoolValue(org.VMScanEnabled),
	})
}
