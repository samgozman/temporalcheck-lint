// analysistest fixture module. The replaces point the Temporal SDK and
// github.com/google/uuid imports at the shared local stubs, so fixtures resolve
// offline and in IDEs. The Go tool ignores testdata/, so this never affects the
// root module.
module workflowidfixtures

go 1.23.0

require (
	github.com/google/uuid v0.0.0
	go.temporal.io/sdk v0.0.0
)

replace (
	github.com/google/uuid => ../../internal/uuidstub
	go.temporal.io/sdk => ../../internal/sdkstub
)
