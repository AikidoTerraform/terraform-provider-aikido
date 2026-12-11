package helpers

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestInt64SetValues(t *testing.T) {
	tests := []struct {
		name string
		set  types.Set
		want []int64
	}{
		{
			name: "values",
			set:  types.SetValueMust(types.Int64Type, []attr.Value{types.Int64Value(1234), types.Int64Value(5678)}),
			want: []int64{1234, 5678},
		},
		{
			name: "null set",
			set:  types.SetNull(types.Int64Type),
			want: []int64{},
		},
		{
			name: "unknown set",
			set:  types.SetUnknown(types.Int64Type),
			want: []int64{},
		},
		{
			name: "empty set",
			set:  types.SetValueMust(types.Int64Type, []attr.Value{}),
			want: []int64{},
		},
		{
			name: "skips null and unknown elements",
			set:  types.SetValueMust(types.Int64Type, []attr.Value{types.Int64Value(7), types.Int64Null(), types.Int64Unknown()}),
			want: []int64{7},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Int64SetValues(test.set); !reflect.DeepEqual(got, test.want) {
				t.Errorf("Int64SetValues() = %#v, want %#v", got, test.want)
			}
		})
	}
}
