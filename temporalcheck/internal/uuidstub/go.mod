// Local stub for github.com/google/uuid, used by the workflowid fixtures via a
// replace directive. It declares only the functions the analyzer matches, with
// the real package's signatures. It is its own module, so the root module's
// ./... never builds it.
module github.com/google/uuid

go 1.23.0
