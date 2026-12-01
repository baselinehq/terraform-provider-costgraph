package provider

import (
	"errors"
	"slices"

	costgraph "github.com/baselinehq/costgraph-go"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

func addAPIError(diagnostics *diag.Diagnostics, summary string, err error, attributes ...string) {
	var apiError *costgraph.APIError
	if errors.As(err, &apiError) {
		field := apiError.DiagnosticField()
		if field != "" && slices.Contains(attributes, field) {
			diagnostics.AddAttributeError(path.Root(field), summary, err.Error())
			return
		}
	}
	diagnostics.AddError(summary, err.Error())
}
