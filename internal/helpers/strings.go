package helpers

import (
	"fmt"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

// FirstNonPrintableOrSpace returns the first non-printable rune or space, if any.
func FirstNonPrintableOrSpace(value string) (rune, bool) {
	for _, char := range value {
		if !unicode.IsPrint(char) || char == ' ' {
			return char, true
		}
	}
	return 0, false
}

// NonPrintableStringDiagnostics reports the first non-printable rune or space in a filter.
func NonPrintableStringDiagnostics(attribute, value string) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if char, found := FirstNonPrintableOrSpace(value); found {
		diagnostics.AddAttributeError(
			path.Root(attribute),
			fmt.Sprintf("Invalid %s filter", attribute),
			fmt.Sprintf("The %s filter must contain only printable, non-space characters. Remove %U and try again.", attribute, char),
		)
	}
	return diagnostics
}
