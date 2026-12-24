package clouds

const ProviderGCP = "gcp"

// GCPDetails holds GCP-specific fields. On the public API they are flat on the
// cloud object; Cloud.UnmarshalJSON / MarshalJSON project them here.
type GCPDetails struct {
	ProjectID           string             `json:"external_id"`
	IsManagementAccount bool               `json:"is_management_account"`
	Organization        *CloudOrganization `json:"organization"`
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
