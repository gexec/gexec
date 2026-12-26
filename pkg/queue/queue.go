package queue

//go:generate mockgen -source queue.go -destination mock.go -package queue

import (
	"context"
	"fmt"

	"github.com/gexec/gexec/pkg/config"
)

// Broker defines the interface used by the rest of the app to publish and
// subscribe to lightweight cross-process notifications, regardless of
// whether the underlying NATS instance is embedded or external. This is
// NOT a durable queue — messages published to a subject with no current
// subscriber are dropped; durability lives in the database, this is purely
// a notification bus (see pkg/dispatch for how that's used safely).
type Broker interface {
	// Publish fires a notification on subject. If nothing is currently
	// subscribed, the message is silently dropped.
	Publish(ctx context.Context, subject string, payload []byte) error

	// Subscribe registers handler to be called for every message published
	// on subject, returning a function to stop receiving them.
	Subscribe(ctx context.Context, subject string, handler func(payload []byte)) (unsubscribe func() error, err error)

	// Ready reports whether the broker is ready to serve requests.
	Ready(ctx context.Context) error

	// Close releases any resources held by the broker.
	Close() error
}

// New builds a Broker for the given config, choosing embedded or external
// mode based on cfg.Driver: nats connects to an
// external NATS server, embedded runs one in the process.
func New(cfg config.Queue) (Broker, error) {
	switch cfg.Driver {
	case "nats":
		return newExternal(cfg)
	case "redis":
		return nil, fmt.Errorf("queue driver redis is not implemented yet")
	}

	return newEmbedded(cfg)
}
