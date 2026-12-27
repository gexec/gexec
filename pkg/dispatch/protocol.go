package dispatch

import (
	"encoding/json"
	"time"
)

// MessageType identifies the kind of payload carried by an Envelope.
type MessageType string

const (
	// MessageJobAssign is sent server -> runner to hand over a job to run.
	MessageJobAssign MessageType = "job.assign"

	// MessageJobAck is sent runner -> server to confirm a job was received.
	MessageJobAck MessageType = "job.ack"

	// MessageJobStatus is sent runner -> server to report a status change.
	MessageJobStatus MessageType = "job.status"

	// MessageJobOutput is sent runner -> server with one chunk of log output.
	MessageJobOutput MessageType = "job.output"

	// MessageJobCancel is sent server -> runner to request cancellation.
	MessageJobCancel MessageType = "job.cancel"

	// MessageRunnerHello is sent runner -> server as the very first message
	// of every connection, to tell which jobs the runner is still running, so
	// both sides agree on the state after a reconnect.
	MessageRunnerHello MessageType = "runner.hello"

	// MessageSeqAck is sent server -> runner to confirm that all messages up
	// to a sequence number were processed and may be dropped from the
	// runner's outbox.
	MessageSeqAck MessageType = "seq.ack"
)

const (
	// MaxMessageSize is the largest message either side accepts. The default
	// of the websocket library is only 32 KiB, which a job assignment with an
	// inventory, environment and vaults, or a long output line, can exceed.
	MaxMessageSize = 16 << 20

	// PingInterval is how often both sides check that the other one is still
	// there, to notice half-open connections that no write error would
	// reveal.
	PingInterval = 20 * time.Second

	// PingTimeout is how long they wait for the answer to such a check.
	PingTimeout = 10 * time.Second

	// WriteTimeout bounds a single write, so a stuck peer cannot block the
	// sender forever.
	WriteTimeout = 30 * time.Second

	// HelloTimeout is how long the server waits for the first message of a
	// new connection.
	HelloTimeout = 15 * time.Second

	// RunnerStaleAfter is how long a runner may stay silent, without a
	// cleanly closed connection, until it counts as gone, e.g. after a crash
	// of the server that held its connection.
	RunnerStaleAfter = 3 * PingInterval

	// ReconnectGrace is how long a job of a vanished runner is given to show
	// up again, before it gets failed. The runner keeps running the job
	// while disconnected and reports everything after it reconnected.
	ReconnectGrace = 2 * time.Minute
)

// Envelope wraps every message exchanged over the runner websocket
// connection, with Payload decoded according to Type.
type Envelope struct {
	Type MessageType `json:"type"`

	// Seq numbers the messages a runner sends, within one runner session, so
	// the server can confirm them and skip repeats. Zero for everything else.
	Seq uint64 `json:"seq,omitempty"`

	Payload json.RawMessage `json:"payload"`
}

// HelloPayload is the first message of a runner connection.
type HelloPayload struct {
	// Session identifies one run of the runner process, sequence numbers are
	// only meaningful within it.
	Session string `json:"session"`

	// Jobs lists the executions the runner is still running.
	Jobs []string `json:"jobs"`
}

// SeqAckPayload confirms all messages up to and including Seq.
type SeqAckPayload struct {
	Seq uint64 `json:"seq"`
}

// JobAssignPayload describes a job handed to a runner, fully resolved
// server-side (decrypted repository/inventory/environment/vault secrets
// included) so the runner itself stays stateless — it never touches the
// database or the encryption passphrase directly, it only ever sees what
// it's handed here, once, over the (expected-to-be-wss://) connection.
type JobAssignPayload struct {
	ExecutionID string `json:"execution_id"`
	Name        string `json:"name"`
	Executor    string `json:"executor"`
	Path        string `json:"path"`
	Arguments   string `json:"arguments"`
	Limit       string `json:"limit"`
	Branch      string `json:"branch"`
	Debug       bool   `json:"debug"`
	// W3C traceparent of the dispatch, so the runner continues its trace.
	Traceparent string           `json:"traceparent,omitempty"`
	Repository  *RepositorySpec  `json:"repository,omitempty"`
	Inventory   *InventorySpec   `json:"inventory,omitempty"`
	Environment *EnvironmentSpec `json:"environment,omitempty"`
	Vaults      []VaultSpec      `json:"vaults,omitempty"`
}

// CredentialSpec carries a decrypted credential's material for whichever
// kind is actually populated on the source Credential.
type CredentialSpec struct {
	Kind       string `json:"kind"` // "empty"|"shell"|"login"
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"private_key,omitempty"`
}

// RepositorySpec resolves a Template's repository for checkout.
type RepositorySpec struct {
	URL        string          `json:"url"`
	Branch     string          `json:"branch"`
	Credential *CredentialSpec `json:"credential,omitempty"`
}

// InventorySpec resolves a Template's inventory, including the connection
// credential and an optional become/sudo credential.
type InventorySpec struct {
	Kind       string          `json:"kind"` // "static"|"file"
	Content    string          `json:"content"`
	Credential *CredentialSpec `json:"credential,omitempty"`
	Become     *CredentialSpec `json:"become,omitempty"`
}

// EnvironmentSpec resolves a Template's environment: Vars become ansible
// extra-vars, Env becomes process environment variables for the subprocess.
type EnvironmentSpec struct {
	Vars map[string]string `json:"vars,omitempty"`
	Env  map[string]string `json:"env,omitempty"`
}

// VaultSpec resolves one of a Template's vaults — either a plain password
// (resolved from its Credential) or a password-returning script.
type VaultSpec struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"` // "password"|"script"
	Password string `json:"password,omitempty"`
	Script   string `json:"script,omitempty"`
}

// JobStatusPayload reports a status transition for a job. Status matches
// one of model.ExecutionStatus's values.
type JobStatusPayload struct {
	ExecutionID string `json:"execution_id"`
	Status      string `json:"status"`
}

// JobOutputPayload carries one chunk of log output for a job.
type JobOutputPayload struct {
	// ID identifies the chunk, so a chunk sent twice, because a connection
	// dropped before it was confirmed, is stored once.
	ID          string `json:"id,omitempty"`
	ExecutionID string `json:"execution_id"`
	Content     string `json:"content"`
}

// JobCancelPayload requests cancellation of a running job.
type JobCancelPayload struct {
	ExecutionID string `json:"execution_id"`
}

// Encode wraps a payload value into an Envelope ready to send, used by both
// the server-side Hub and the gexec-runner client so the wire format is
// defined in exactly one place.
func Encode(typ MessageType, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)

	if err != nil {
		return nil, err
	}

	return json.Marshal(Envelope{
		Type:    typ,
		Payload: raw,
	})
}

// EncodeSeq is Encode for the messages a runner numbers.
func EncodeSeq(typ MessageType, seq uint64, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)

	if err != nil {
		return nil, err
	}

	return json.Marshal(Envelope{
		Type:    typ,
		Seq:     seq,
		Payload: raw,
	})
}
