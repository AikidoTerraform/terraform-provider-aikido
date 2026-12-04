package resources

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/AikidoTerraform/terraform-provider-aikido/internal/clouds"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func TestGCPCloudSchema(t *testing.T) {
	ctx := context.Background()
	var response resource.SchemaResponse
	(&GCPCloudResource{}).Schema(ctx, resource.SchemaRequest{}, &response)
	if diagnostics := response.Schema.ValidateImplementation(ctx); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
}

func TestGCPCloudModelFromAPI(t *testing.T) {
	tests := []struct {
		name         string
		cloud        clouds.Cloud
		wantOrg      bool
		wantFolders  []string
		wantProjects []string
	}{
		{
			name: "single project",
			cloud: clouds.Cloud{ID: 7, Name: "GCP production", Provider: clouds.ProviderGCP,
				Environment: clouds.EnvironmentProduction, ExternalID: "project-one", LastScannedAt: -1,
				GCP: &clouds.GCPDetails{}},
		},
		{
			name: "management project",
			cloud: clouds.Cloud{ID: 8, Name: "GCP organization", Provider: clouds.ProviderGCP,
				Environment: clouds.EnvironmentMixed, ExternalID: "management-project", LastScannedAt: -1,
				GCP: &clouds.GCPDetails{IsManagementAccount: true, Organization: &clouds.CloudOrganization{
					OrganizationID: "123", SyncedUnitIDs: "folders/456,folders/789",
					ExcludedFolders: "folders/999", ExcludedAccounts: "projects/blocked",
				}}},
			wantOrg: true, wantFolders: []string{"456", "789"}, wantProjects: []string{"blocked"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			model, diagnostics := gcpCloudModelFromAPI(context.Background(), test.cloud)
			if diagnostics.HasError() {
				t.Fatal(diagnostics)
			}
			if model.ProjectID.ValueString() != test.cloud.ExternalID || !model.AccessKey.IsNull() {
				t.Fatalf("model = %#v", model)
			}
			if model.Organization.IsNull() != !test.wantOrg {
				t.Fatalf("organization null = %t, want %t", model.Organization.IsNull(), !test.wantOrg)
			}
			if !test.wantOrg {
				return
			}
			var organization GCPOrganizationModel
			if diagnostics := model.Organization.As(context.Background(), &organization, basetypes.ObjectAsOptions{}); diagnostics.HasError() {
				t.Fatal(diagnostics)
			}
			if got := stringValues(context.Background(), organization.IncludedFolders); !reflect.DeepEqual(got, test.wantFolders) {
				t.Errorf("included folders = %v, want %v", got, test.wantFolders)
			}
			if got := stringValues(context.Background(), organization.ExcludedProjects); !reflect.DeepEqual(got, test.wantProjects) {
				t.Errorf("excluded projects = %v, want %v", got, test.wantProjects)
			}
		})
	}
}

func TestCreateGCPOrganizationInput(t *testing.T) {
	organization, diagnostics := types.ObjectValueFrom(context.Background(), gcpOrganizationAttributeTypes(), GCPOrganizationModel{
		OrganizationID:       types.StringValue("123"),
		IncludedFolders:      types.ListValueMust(types.StringType, []attr.Value{types.StringValue("456")}),
		ExcludedFolders:      types.ListValueMust(types.StringType, []attr.Value{types.StringValue("789")}),
		ExcludedProjects:     types.ListValueMust(types.StringType, []attr.Value{types.StringValue("blocked")}),
		ContainerScanEnabled: types.BoolValue(true),
	})
	if diagnostics.HasError() {
		t.Fatal(diagnostics)
	}

	input, diagnostics := createGCPOrganizationInput(context.Background(), GCPCloudModel{
		Name: types.StringValue("GCP organization"), ProjectID: types.StringValue("management-project"),
		AccessKey: types.StringValue(`{"type":"service_account"}`), Environment: types.StringValue("mixed"),
		Organization: organization,
	})
	if diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	if input.OrganizationConfig.OrganizationID != "123" ||
		input.OrganizationConfig.IncludedFolders != "456" ||
		input.OrganizationConfig.ExcludedFolders != "789" ||
		input.OrganizationConfig.ExcludedProjects != "blocked" ||
		!input.OrganizationConfig.ContainerScanEnabled {
		t.Fatalf("organization input = %#v", input)
	}
}

func TestGCPCloudCreateReadUpdateDelete(t *testing.T) {
	listed := clouds.Cloud{ID: 42, Name: "GCP production", Provider: clouds.ProviderGCP,
		Environment: clouds.EnvironmentProduction, ExternalID: "project-one", LastScannedAt: -1,
		GCP: &clouds.GCPDetails{}}
	var createBody, credentialsBody map[string]any
	var order []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		order = append(order, request.Method+" "+request.URL.Path)
		switch {
		case request.Method == http.MethodPost && request.URL.Path == clouds.GCPBasePath:
			_ = json.NewDecoder(request.Body).Decode(&createBody)
			_ = json.NewEncoder(w).Encode(map[string]int64{"id": listed.ID})
		case request.Method == http.MethodGet && request.URL.Path == clouds.BasePath:
			_ = json.NewEncoder(w).Encode([]clouds.Cloud{listed})
		case request.Method == http.MethodPut && request.URL.Path == clouds.DetailPath(listed.ID):
		case request.Method == http.MethodPut && request.URL.Path == clouds.GCPBasePath+"/42/credentials":
			_ = json.NewDecoder(request.Body).Decode(&credentialsBody)
		case request.Method == http.MethodDelete && request.URL.Path == clouds.DetailPath(listed.ID):
			_, _ = io.WriteString(w, `{"success":true}`)
		default:
			http.NotFound(w, request)
		}
	}))
	t.Cleanup(srv.Close)

	resource := &GCPCloudResource{client: testClient(srv)}
	planned := GCPCloudModel{Name: types.StringValue("GCP production"), ProjectID: types.StringValue("project-one"),
		AccessKey: types.StringValue("old-secret"), Environment: types.StringValue("production"),
		Organization: types.ObjectNull(gcpOrganizationAttributeTypes())}
	id, err := clouds.CreateGCP(context.Background(), resource.client, clouds.CreateGCPInput{
		Name: planned.Name.ValueString(), ProjectID: planned.ProjectID.ValueString(),
		AccessKey: planned.AccessKey.ValueString(), Environment: planned.Environment.ValueString(),
	})
	if err != nil || id != listed.ID {
		t.Fatalf("create id = %d, err = %v", id, err)
	}
	if createBody["access_key"] != "old-secret" {
		t.Fatalf("create body = %#v", createBody)
	}

	state, diagnostics := resource.readBack(context.Background(), id, planned)
	if diagnostics.HasError() || !state.AccessKey.Equal(planned.AccessKey) {
		t.Fatalf("readBack state = %#v, diagnostics = %v", state, diagnostics)
	}
	if err := clouds.UpdateGCPCloudCredentials(context.Background(), resource.client, id, clouds.UpdateGCPCloudCredentialsInput{AccessKey: "new-secret"}); err != nil {
		t.Fatal(err)
	}
	if credentialsBody["access_key"] != "new-secret" {
		t.Fatalf("credentials body = %#v", credentialsBody)
	}
	if err := clouds.Delete(context.Background(), resource.client, id); err != nil {
		t.Fatal(err)
	}
	if len(order) != 4 {
		t.Fatalf("request order = %v", order)
	}
}

func stringValues(ctx context.Context, list types.List) []string {
	var values []string
	if diagnostics := list.ElementsAs(ctx, &values, false); diagnostics.HasError() {
		return nil
	}
	return values
}
