package activity

import (
	"context"

	"go.temporal.io/sdk/internal"
)

// RecordHeartbeat mirrors the SDK function an activity calls to report
// progress. The heartbeat analyzer looks for it in an activity's body.
func RecordHeartbeat(ctx context.Context, details ...interface{}) {}

// ErrResultPending, GetInfo and Info mirror the SDK's asynchronous completion:
// an activity that returns ErrResultPending, or hands on Info's TaskToken, is
// heartbeated through the client by whatever holds the token. The heartbeat
// analyzer treats both as "may heartbeat".
var ErrResultPending = internal.ErrActivityResultPending

type Info = internal.ActivityInfo

func GetInfo(ctx context.Context) Info { return Info{} }
