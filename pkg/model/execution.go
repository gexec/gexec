package model

import (
	"context"
	"fmt"
	"time"

	"github.com/uptrace/bun"
)

// ExecutionStatus defines a custom type for execution status.
type ExecutionStatus string

const (
	// ExecutionStatusWaiting defines the status waiting.
	ExecutionStatusWaiting ExecutionStatus = "waiting"

	// ExecutionStatusStarting defines the status starting.
	ExecutionStatusStarting ExecutionStatus = "starting"

	// ExecutionStatusConfirm defines the status confirm.
	ExecutionStatusConfirm ExecutionStatus = "confirm"

	// ExecutionStatusConfirmed defines the status confirmed.
	ExecutionStatusConfirmed ExecutionStatus = "confirmed"

	// ExecutionStatusRejected defines the status rejected.
	ExecutionStatusRejected ExecutionStatus = "rejected"

	// ExecutionStatusRunning defines the status running.
	ExecutionStatusRunning ExecutionStatus = "running"

	// ExecutionStatusStopping defines the status stopping.
	ExecutionStatusStopping ExecutionStatus = "stopping"

	// ExecutionStatusStopped defines the status stopped.
	ExecutionStatusStopped ExecutionStatus = "stopped"

	// ExecutionStatusSuccess defines the status success.
	ExecutionStatusSuccess ExecutionStatus = "success"

	// ExecutionStatusFailure defines the status failure.
	ExecutionStatusFailure ExecutionStatus = "failure"
)

var (
	_ bun.BeforeAppendModelHook = (*Execution)(nil)
	_ bun.AfterScanRowHook      = (*Event)(nil)
)

// Execution defines the model for executions table.
type Execution struct {
	bun.BaseModel `bun:"table:executions"`

	ID          string          `bun:",pk,type:varchar(26)"`
	ProjectID   string          `bun:"type:varchar(26)"`
	Project     *Project        `bun:"rel:belongs-to,join:project_id=id"`
	TemplateID  string          `bun:"type:varchar(26)"`
	Template    *Template       `bun:"rel:belongs-to,join:template_id=id"`
	RunnerID    string          `bun:",nullzero,type:varchar(26)"`
	Name        string          `bun:"-"`
	Status      ExecutionStatus `bun:"type:varchar(255)"`
	Path        string          `bun:"type:varchar(255)"`
	Environment string          `bun:"type:varchar(255)"`
	Secret      string          `bun:"type:varchar(255)"`
	Limit       string          `bun:"type:varchar(255)"`
	Branch      string          `bun:"type:varchar(255)"`
	Debug       bool            `bun:"type:bool"`
	AckedAt     *time.Time      `bun:",nullzero"`
	CreatedAt   time.Time       `bun:",nullzero,notnull,default:current_timestamp"`
	UpdatedAt   time.Time       `bun:",nullzero,notnull,default:current_timestamp"`
}

// BeforeAppendModel implements the bun hook interface.
func (m *Execution) BeforeAppendModel(_ context.Context, query bun.Query) error {
	switch query.(type) {
	case *bun.InsertQuery:
		if m.ID == "" {
			m.ID = NewID()
		}

		m.Status = ExecutionStatusWaiting
		m.CreatedAt = time.Now()
		m.UpdatedAt = time.Now()
	case *bun.UpdateQuery:
		if m.ID == "" {
			m.ID = NewID()
		}

		m.UpdatedAt = time.Now()
	}

	m.Name = fmt.Sprintf(
		"#%s",
		m.ID,
	)

	return nil
}

// AfterScanRow implements the bun hook interface.
func (m *Execution) AfterScanRow(_ context.Context) error {
	m.Name = fmt.Sprintf(
		"#%s",
		m.ID,
	)

	return nil
}

// SerializeSecret ensures to encrypt all related secrets stored on the database.
func (m *Execution) SerializeSecret(passphrase string) error {
	if m.Template != nil {
		if err := m.Template.SerializeSecret(passphrase); err != nil {
			return err
		}
	}

	return nil
}

// DeserializeSecret ensures to decrypt all related secrets stored on the database.
func (m *Execution) DeserializeSecret(passphrase string) error {
	if m.Template != nil {
		if err := m.Template.DeserializeSecret(passphrase); err != nil {
			return err
		}
	}

	return nil
}
