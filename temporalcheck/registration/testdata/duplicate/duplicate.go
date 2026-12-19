// Package duplicate registers the same name twice on one worker in every way
// the SDK panics on.
package duplicate

import (
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/payments"
)

func sameMethodTwice(c client.Client) {
	acts := &payments.TransferActivities{}
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterActivity(acts.Charge)
	w.RegisterActivity(acts.Refund)
	w.RegisterActivity(acts.Charge) // want `RegisterActivity: activity "Charge" is already registered on worker "w" by acts.Charge at duplicate/duplicate.go:17; the SDK panics at startup \(duplicate\)`
}

// mergedTwice is the shape a clean git merge of two branches produces: both
// added the same lines a few lines apart.
func mergedTwice(c client.Client) {
	acts := &payments.TransferActivities{}
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(payments.RenewalWorkflow)
	w.RegisterActivity(acts.Charge)
	w.RegisterActivity(acts.Refund)
	w.RegisterWorkflow(payments.TransferWorkflow)
	w.RegisterActivity(acts.Charge)              // want `activity "Charge" is already registered on worker "w" by acts.Charge at duplicate/duplicate.go:28`
	w.RegisterActivity(acts.Refund)              // want `activity "Refund" is already registered`
	w.RegisterWorkflow(payments.RenewalWorkflow) // want `RegisterWorkflow: workflow "RenewalWorkflow" is already registered`
}

// sameNameDifferentTypes: the SDK drops the receiver, so both register "Charge".
func sameNameDifferentTypes(w worker.Worker) {
	w.RegisterActivity((&payments.TransferActivities{}).Charge)
	w.RegisterActivity((&payments.LedgerActivities{}).Charge) // want `activity "Charge" is already registered on worker "w" by \(&payments.TransferActivities\{\}\).Charge`
}

// structThenMethod: registering *T registers each exported activity method.
func structThenMethod(w worker.Worker) {
	acts := &payments.TransferActivities{}
	w.RegisterActivity(acts)
	w.RegisterActivity(acts.Refund) // want `activity "Refund" is already registered on worker "w" by acts at`
}

func methodThenStruct(w worker.Worker) {
	acts := &payments.TransferActivities{}
	w.RegisterActivity(acts.Lookup)
	w.RegisterActivity(acts) // want `activity "Lookup" is already registered on worker "w" by acts.Lookup`
}

func structTwice(w worker.Worker) {
	w.RegisterActivity(&payments.TransferActivities{})
	w.RegisterActivity(new(payments.TransferActivities)) // want `activity "Charge" is already registered .* \(and 2 more names\);`
}

func promoted(w worker.Worker) {
	reports := &payments.ReportActivities{}
	w.RegisterActivity(reports)
	w.RegisterActivity(reports.Record) // want `activity "Record" is already registered`
}

func methodExpression(w worker.Worker) {
	w.RegisterActivity((*payments.TransferActivities).Charge)
	w.RegisterActivity((&payments.LedgerActivities{}).Charge) // want `activity "Charge" is already registered`
}

func sameOptionName(w worker.Registry) {
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{Name: "send"})
	w.RegisterActivityWithOptions((&payments.LedgerActivities{}).Charge, activity.RegisterOptions{Name: "send"}) // want `RegisterActivityWithOptions: activity "send" is already registered`
	w.RegisterWorkflowWithOptions(payments.RenewalWorkflow, workflow.RegisterOptions{Name: "renew"})
	w.RegisterWorkflowWithOptions(payments.TransferWorkflow, workflow.RegisterOptions{Name: "renew"}) // want `RegisterWorkflowWithOptions: workflow "renew" is already registered`
}

// structPrefix: a struct registered with a Name prefix registers "pay.Charge"
// and friends, so the same prefix twice collides.
func structPrefix(w worker.ActivityRegistry) {
	w.RegisterActivityWithOptions(&payments.TransferActivities{}, activity.RegisterOptions{Name: "pay."})
	w.RegisterActivityWithOptions(&payments.TransferActivities{}, activity.RegisterOptions{Name: "pay."}) // want `activity "pay.Charge" is already registered`
}

// enclosingBlock: the first registration always runs before the one in the
// branch, so the branch panics whenever it is taken.
func enclosingBlock(w worker.Worker, extra bool) {
	w.RegisterActivity(payments.Notify)
	if extra {
		w.RegisterActivity(payments.Notify) // want `activity "Notify" is already registered`
	}
}

// laterCheckDisabled: the first call registers the name with the check off;
// the later call still checks, and panics.
func laterCheckDisabled(w worker.Worker) {
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{DisableAlreadyRegisteredCheck: true})
	w.RegisterActivity(payments.Notify) // want `activity "Notify" is already registered`
}

func packageLevel(w worker.Worker) {
	w.RegisterWorkflow(payments.RenewalWorkflow)
	w.RegisterWorkflow((payments.RenewalWorkflow)) // want `workflow "RenewalWorkflow" is already registered`
}
