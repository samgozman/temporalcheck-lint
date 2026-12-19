package internal

// StartWorkflowOptions mirrors the SDK struct, re-exported as
// client.StartWorkflowOptions. The workflowid analyzer reads ID.
type StartWorkflowOptions struct {
	ID        string
	TaskQueue string
}
