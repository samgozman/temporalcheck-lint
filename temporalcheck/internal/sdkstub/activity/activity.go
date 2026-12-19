// Package activity is a stand-in for go.temporal.io/sdk/activity. Like the real
// SDK it re-exports the registration options from internal as aliases
// (type RegisterOptions = internal.RegisterActivityOptions).
package activity

import "go.temporal.io/sdk/internal"

type (
	RegisterOptions        = internal.RegisterActivityOptions
	DynamicRegisterOptions = internal.DynamicRegisterActivityOptions
)
