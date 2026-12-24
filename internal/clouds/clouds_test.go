package clouds

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCloudJSONRoundTrip(t *testing.T) {
	raw := []byte(`{
		"id": 1,
		"name": "prod",
		"provider": "aws",
		"environment": "production",
		"external_id": "000000000000",
		"last_scanned_at": -1,
		"role_arn": "arn:aws:iam::000000000000:role/aikido",
		"is_management_account": false
	}`)

	var cloud Cloud
	if err := json.Unmarshal(raw, &cloud); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if cloud.Name != "prod" || cloud.AWS == nil || cloud.AWS.RoleARN == "" {
		t.Fatalf("cloud = %#v", cloud)
	}

	encoded, err := json.Marshal(cloud)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var flat map[string]any
	if err := json.Unmarshal(encoded, &flat); err != nil {
		t.Fatalf("re-unmarshal: %v", err)
	}
	if flat["role_arn"] != "arn:aws:iam::000000000000:role/aikido" {
		t.Fatalf("flat = %#v", flat)
	}
	if _, ok := flat["aws"]; ok {
		t.Fatalf("aws key should not be present: %#v", flat)
	}
}

func TestSplitCommaSeparated(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", []string{}},
		{"  ", []string{}},
		{"r-abcd", []string{"r-abcd"}},
		{"r-abcd,ou-1", []string{"r-abcd", "ou-1"}},
		{" r-abcd , ou-1 , ", []string{"r-abcd", "ou-1"}},
	}

	for _, test := range tests {
		got := SplitCommaSeparated(test.in)
		if len(got) != len(test.want) {
			t.Fatalf("SplitCommaSeparated(%q) = %v, want %v", test.in, got, test.want)
		}
		for i := range got {
			if got[i] != test.want[i] {
				t.Fatalf("SplitCommaSeparated(%q) = %v, want %v", test.in, got, test.want)
			}
		}
	}
}

func TestGCPOrganizationScopeIDs(t *testing.T) {
	if got := GCPOrganizationFolderIDs("organizations/123", "123"); len(got) != 0 {
		t.Fatalf("organization scope = %v, want empty", got)
	}
	if got := GCPOrganizationFolderIDs("folders/456,folders/789", "123"); strings.Join(got, ",") != "456,789" {
		t.Fatalf("folder scope = %v", got)
	}
	if got := GCPIDsWithPrefix("folders/456,projects/blocked", "folders/"); strings.Join(got, ",") != "456" {
		t.Fatalf("filtered IDs = %v", got)
	}
}
