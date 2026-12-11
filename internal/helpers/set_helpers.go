package helpers

import "github.com/hashicorp/terraform-plugin-framework/types"

// Int64SetValues flattens a set of int64 attributes. A null or unknown set
// flattens to an empty slice, which is what the API expects for "no IDs".
func Int64SetValues(set types.Set) []int64 {
	ids := make([]int64, 0, len(set.Elements()))
	for _, element := range set.Elements() {
		id, isInt64 := element.(types.Int64)
		if !isInt64 || id.IsNull() || id.IsUnknown() {
			continue
		}

		ids = append(ids, id.ValueInt64())
	}

	return ids
}
