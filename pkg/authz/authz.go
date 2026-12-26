package authz

//go:generate mockgen -source authz.go -destination mock.go -package authz

import (
	"context"
	"time"

	"github.com/gexec/gexec/pkg/config"
)

// TupleKey represents a single OpenFGA relationship tuple.
type TupleKey struct {
	Object    string
	Relation  string
	Subject   string
	CreatedAt time.Time
}

// Checker defines the interface used by the rest of the app to perform
// authorization checks and manage relationship tuples, regardless of
// whether the underlying OpenFGA instance is embedded or external.
type Checker interface {
	// Check reports whether subject has relation on object.
	Check(ctx context.Context, subject, relation, object string) (bool, error)

	// Write creates the given tuples, ignoring already-existing ones.
	Write(ctx context.Context, tuples ...TupleKey) error

	// Delete removes the given tuples, ignoring already-missing ones.
	Delete(ctx context.Context, tuples ...TupleKey) error

	// Read returns every tuple stored on object for any of the given relations.
	Read(ctx context.Context, object string, relations ...string) ([]TupleKey, error)

	// ListObjects returns every object of objectType on which subject has relation.
	ListObjects(ctx context.Context, subject, relation, objectType string) ([]string, error)

	// ReadByUser returns every tuple where subject is the user, scoped to
	// objects of objectType and any of the given relations.
	ReadByUser(ctx context.Context, subject, objectType string, relations ...string) ([]TupleKey, error)

	// ReadAll returns every tuple currently stored.
	ReadAll(ctx context.Context) ([]TupleKey, error)

	// Ready reports whether the checker is ready to serve requests.
	Ready(ctx context.Context) error

	// Close releases any resources held by the checker.
	Close() error
}

// New builds a Checker for the given config, choosing embedded or external
// mode based on cfg.Mode.
func New(cfg config.Authz) (Checker, error) {
	if cfg.Mode == "external" {
		return newExternal(cfg)
	}

	return newEmbedded(cfg)
}
