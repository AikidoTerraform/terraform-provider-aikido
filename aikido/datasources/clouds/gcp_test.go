package clouds

import (
	"context"
	"testing"

	"github.com/AikidoTerraform/terraform-provider-aikido/internal/clouds"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func TestGCPObjectValue(t *testing.T) {
	ctx := context.Background()
	details := &clouds.GCPDetails{
		ProjectID:           "project-one",
		IsManagementAccount: true,
		Organization: &clouds.CloudOrganization{
			OrganizationID:   "123",
			SyncedUnitIDs:    "folders/456",
			ExcludedFolders:  "folders/789",
			ExcludedAccounts: "projects/blocked",
		},
	}
	object, diagnostics := GCPObjectValue(ctx, details)
	if diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	var gcp gcpModel
	if d := object.As(ctx, &gcp, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatal(d)
	}
	if !gcp.IsManagementAccount.ValueBool() || gcp.ProjectID.ValueString() != details.ProjectID || gcp.Organization.IsNull() {
		t.Fatalf("unexpected GCP model: %#v", gcp)
	}
	var org gcpOrganizationModel
	if d := gcp.Organization.As(ctx, &org, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatal(d)
	}
	if org.OrganizationID != types.StringValue("123") {
		t.Fatalf("organization_id = %v", org.OrganizationID)
	}
	if org.IncludedFolders.Elements()[0] != types.StringValue("456") ||
		org.ExcludedFolders.Elements()[0] != types.StringValue("789") ||
		org.ExcludedProjects.Elements()[0] != types.StringValue("blocked") {
		t.Fatalf("unexpected GCP organization: %#v", org)
	}

	details.IsManagementAccount = false
	details.Organization = nil
	object, diagnostics = GCPObjectValue(ctx, details)
	if diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	if d := object.As(ctx, &gcp, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatal(d)
	}
	if !gcp.Organization.IsNull() {
		t.Fatal("expected organization to be null for single-account clouds")
	}

	object, diagnostics = GCPObjectValue(ctx, nil)
	if diagnostics.HasError() || !object.Equal(types.ObjectNull(GCPAttributeTypes())) {
		t.Fatalf("expected typed null for absent GCP details: %v, %v", object, diagnostics)
	}
}
