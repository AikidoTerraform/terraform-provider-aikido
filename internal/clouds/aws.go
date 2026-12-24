package clouds

const ProviderAWS = "aws"

// AWSDetails holds AWS-specific fields. On the public API they are flat on the
// cloud object; Cloud.UnmarshalJSON / MarshalJSON project them here.
type AWSDetails struct {
	RoleARN             string             `json:"role_arn"`
	IsManagementAccount bool               `json:"is_management_account"`
	Organization        *CloudOrganization `json:"organization"`
}
