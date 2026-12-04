package clouds

import (
	"context"
	"net/http"
	"strconv"

	"github.com/AikidoTerraform/terraform-provider-aikido/internal/client"
)

const (
	ProviderGCP = "gcp"
	GCPBasePath = "/public/v1/clouds/gcp"
	GCPOrgPath  = "/public/v1/clouds/gcp/management-project"
)

// GCPDetails holds GCP-specific fields. On the public API they are flat on the
// cloud object; Cloud.UnmarshalJSON / MarshalJSON project them here.
type GCPDetails struct {
	ProjectID           string             `json:"external_id"`
	IsManagementAccount bool               `json:"is_management_account"`
	Organization        *CloudOrganization `json:"organization"`
}

type CreateGCPInput struct {
	Name        string `json:"name"`
	ProjectID   string `json:"project_id"`
	AccessKey   string `json:"access_key"`
	Environment string `json:"environment"`
}

type CreateGCPOrganizationInput struct {
	Name               string                `json:"name"`
	ProjectID          string                `json:"project_id"`
	AccessKey          string                `json:"access_key"`
	Environment        string                `json:"environment"`
	OrganizationConfig GCPOrganizationConfig `json:"organization_config"`
}

type GCPOrganizationConfig struct {
	OrganizationID       string `json:"organization_id"`
	IncludedFolders      string `json:"include_folders,omitempty"`
	ExcludedFolders      string `json:"exclude_folders,omitempty"`
	ExcludedProjects     string `json:"exclude_projects,omitempty"`
	ContainerScanEnabled bool   `json:"enable_ar_scanning,omitempty"`
	VMScanEnabled        bool   `json:"enable_vm_scanning,omitempty"`
}

type UpdateGCPCloudCredentialsInput struct {
	AccessKey string `json:"access_key"`
}

// CreateGCP connects a single GCP account and returns its new ID.
func CreateGCP(ctx context.Context, apiClient *client.Client, input CreateGCPInput) (int64, error) {
	defer client.InvalidateCached(apiClient, cacheKey)

	var created struct {
		ID int64 `json:"id"`
	}

	if err := apiClient.Do(ctx, http.MethodPost, GCPBasePath, input, &created); err != nil {
		return 0, err
	}

	return created.ID, nil
}

// CreateGCPOrganization connects an GCP Organization via its management account
// and returns its new ID.
func CreateGCPOrganization(ctx context.Context, apiClient *client.Client, input CreateGCPOrganizationInput) (int64, error) {
	defer client.InvalidateCached(apiClient, cacheKey)

	var created struct {
		ID int64 `json:"cloud_id"`
	}

	if err := apiClient.Do(ctx, http.MethodPost, GCPOrgPath, input, &created); err != nil {
		return 0, err
	}

	return created.ID, nil
}

// Update the IAM role ARN for a single-account GCP cloud connection.
// Updating IAM roles for organization-linked clouds is not allowed.
// Reconnect the cloud to change the IAM role.
func UpdateGCPCloudCredentials(ctx context.Context, apiClient *client.Client, id int64, input UpdateGCPCloudCredentialsInput) error {
	defer client.InvalidateCached(apiClient, cacheKey)
	return apiClient.Do(ctx, http.MethodPut, GCPBasePath+"/"+strconv.FormatInt(id, 10)+"/credentials", input, nil)
}

// GCPOrganizationFolderIDs converts Core's organization/folder scope values
// to the folder IDs exposed by the Terraform schema.
func GCPOrganizationFolderIDs(value, organizationID string) []string {
	ids := SplitCommaSeparated(value)
	if len(ids) == 1 && ids[0] == "organizations/"+organizationID {
		return []string{}
	}

	return GCPIDsWithPrefix(value, "folders/")
}

// GCPIDsWithPrefix removes a Core resource prefix and ignores values with a
// different prefix.
func GCPIDsWithPrefix(value, prefix string) []string {
	ids := SplitCommaSeparated(value)
	result := make([]string, 0, len(ids))

	for _, id := range ids {
		if len(id) >= len(prefix) && id[:len(prefix)] == prefix {
			result = append(result, id[len(prefix):])
		}
	}

	return result
}

// GCPAddPrefix adds a Core resource prefix to Terraform IDs.
func GCPAddPrefix(values []string, prefix string) []string {
	result := make([]string, len(values))
	for i, value := range values {
		if len(value) >= len(prefix) && value[:len(prefix)] == prefix {
			result[i] = value
		} else {
			result[i] = prefix + value
		}
	}

	return result
}
