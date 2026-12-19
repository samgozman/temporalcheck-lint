// Package uuid is a stand-in for github.com/google/uuid with the same
// signatures for the random and time-based constructors.
package uuid

// UUID is a 128-bit UUID, as in the real package.
type UUID [16]byte

func (u UUID) String() string { return "" }

func New() UUID                      { return UUID{} }
func NewString() string              { return "" }
func NewRandom() (UUID, error)       { return UUID{}, nil }
func NewV7() (UUID, error)           { return UUID{}, nil }
func NewUUID() (UUID, error)         { return UUID{}, nil }
func NewV6() (UUID, error)           { return UUID{}, nil }
func Must(uuid UUID, err error) UUID { return uuid }

// Parse is deterministic: the fixtures use it to show Must around a
// non-random call is not flagged.
func Parse(s string) (UUID, error) { return UUID{}, nil }
