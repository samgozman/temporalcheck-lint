// Package worker is a stand-in for go.temporal.io/sdk/worker. Like the real SDK it
// re-exports the options struct as an alias to the internal definition (type
// Options = internal.WorkerOptions), so the analyzer must resolve that alias -- the
// literal's type surfaces as internal.WorkerOptions, not a type declared here. New
// takes the options as its third argument, which the require-options check inspects.
package worker

import (
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/internal"
	"go.temporal.io/sdk/workflow"
)

// Options is an alias to the internal struct, exactly as the real SDK re-exports
// it. The analyzer resolves the alias to internal.WorkerOptions.
type Options = internal.WorkerOptions

// WorkflowRegistry and ActivityRegistry declare the Register* methods, and
// Registry and Worker embed them, exactly as in the real SDK. A call such as
// w.RegisterActivity therefore resolves to a method of ActivityRegistry in this
// package, whatever static type w has; the registration analyzer matches that.
type (
	WorkflowRegistry interface {
		RegisterWorkflow(w interface{})
		RegisterWorkflowWithOptions(w interface{}, options workflow.RegisterOptions)
		RegisterDynamicWorkflow(w interface{}, options workflow.DynamicRegisterOptions)
	}

	ActivityRegistry interface {
		RegisterActivity(a interface{})
		RegisterActivityWithOptions(a interface{}, options activity.RegisterOptions)
		RegisterDynamicActivity(a interface{}, options activity.DynamicRegisterOptions)
	}

	Registry interface {
		WorkflowRegistry
		ActivityRegistry
	}

	// Worker is a minimal stand-in for the SDK's worker.Worker interface.
	Worker interface {
		Registry
		Start() error
		Run(stopCh <-chan interface{}) error
		Stop()
	}
)

// New mirrors the real worker.New(client, taskQueue, options) shape; the options
// literal is the third argument the require-options check inspects.
func New(c client.Client, taskQueue string, options Options) Worker { return nil }
