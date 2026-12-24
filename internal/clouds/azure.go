package clouds

const ProviderAzure = "azure"

// AzureDetails holds Azure-specific fields. On the public API they are flat on the
// cloud object; Cloud.UnmarshalJSON / MarshalJSON project them here.
type AzureDetails struct {
	ApplicationId       string             `json:"application_id"`
	DirectoryId         string             `json:"directory_id"`
	AzureEnvironment    string             `json:"azure_environment"`
	IsManagementAccount bool               `json:"is_management_account"`
	Organization        *CloudOrganization `json:"organization"`
}

// AzureManagementGroupIDs converts the API sync scope to management group IDs.
func AzureManagementGroupIDs(syncedUnitIDs, directoryID string) []string {
	groups := SplitCommaSeparated(syncedUnitIDs)
	// The API represents tenant root scope with the directory ID.
	if len(groups) == 1 && groups[0] == directoryID {
		return []string{}
	}
	return groups
}
