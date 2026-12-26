package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/uptrace/bun"
)

var (
	_ bun.BeforeAppendModelHook = (*Runner)(nil)
)

// Runner status values, tracking whether a runner is connected and
// available to be assigned a job.
const (
	// RunnerStatusOffline means the runner has no live connection.
	RunnerStatusOffline = "offline"

	// RunnerStatusIdle means the runner is connected and available.
	RunnerStatusIdle = "idle"

	// RunnerStatusBusy means the runner is connected and running a job.
	RunnerStatusBusy = "busy"
)

// Runner defines the model for runners table.
type Runner struct {
	bun.BaseModel `bun:"table:runners"`

	ID         string     `bun:",pk,type:varchar(26)"`
	ProjectID  string     `bun:",nullzero,type:varchar(26)"`
	Project    *Project   `bun:"rel:belongs-to,join:project_id=id"`
	Slug       string     `bun:"type:varchar(255)"`
	Name       string     `bun:"type:varchar(255)"`
	Token      string     `bun:"type:varchar(255)"`
	TokenHash  string     `bun:"type:varchar(64)"`
	Status     string     `bun:"type:varchar(32),default:'offline'"`
	LastSeenAt *time.Time `bun:",nullzero"`

	// ConnectionID identifies the websocket connection that most recently
	// brought the runner online, on whichever server instance holds it.
	ConnectionID string    `bun:",nullzero,type:varchar(26)"`
	CreatedAt    time.Time `bun:",nullzero,notnull,default:current_timestamp"`
	UpdatedAt    time.Time `bun:",nullzero,notnull,default:current_timestamp"`
}

// BeforeAppendModel implements the bun hook interface.
func (m *Runner) BeforeAppendModel(_ context.Context, query bun.Query) error {
	switch query.(type) {
	case *bun.InsertQuery:
		if m.ID == "" {
			m.ID = NewID()
		}

		m.CreatedAt = time.Now()
		m.UpdatedAt = time.Now()
	case *bun.UpdateQuery:
		if m.ID == "" {
			m.ID = NewID()
		}

		m.UpdatedAt = time.Now()
	}

	return nil
}

// HashToken computes the lookup digest for a plaintext runner token. Token
// is stored with reversible encryption (so it can be displayed back to an
// operator), which means it can't be matched with a plain `WHERE token = ?`
// query — a fresh random nonce makes the same plaintext encrypt differently
// every time. TokenHash is a stable, non-reversible digest kept alongside it
// purely for fast, correct lookup during runner authentication.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}

// SerializeSecret ensures to encrypt all related secrets stored on the database.
func (m *Runner) SerializeSecret(passphrase string) error {
	gcm, err := prepareEncrypt(passphrase)

	if err != nil {
		return err
	}

	nonce, err := generateNonce(gcm.NonceSize())

	if err != nil {
		return err
	}

	if m.Token != "" {
		m.TokenHash = HashToken(m.Token)
		m.Token = encryptSecret(gcm, nonce, m.Token)
	}

	return nil
}

// DeserializeSecret ensures to decrypt all related secrets stored on the database.
func (m *Runner) DeserializeSecret(passphrase string) error {
	gcm, err := prepareEncrypt(passphrase)

	if err != nil {
		return err
	}

	if m.Token != "" {
		decrypted, err := decryptSecret(gcm, m.Token)

		if err != nil {
			return err
		}

		m.Token = decrypted
	}

	return nil
}
