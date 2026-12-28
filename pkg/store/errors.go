package store

import (
	"errors"
)

var (
	// ErrNotProvisioned is returned when a login has no user and creating one is not allowed.
	ErrNotProvisioned = errors.New("the user is not provisioned")

	// ErrAlreadyAssigned defines the error if relation is already assigned.
	ErrAlreadyAssigned = errors.New("user pack already exists")

	// ErrNotAssigned defines the error if relation is not assigned.
	ErrNotAssigned = errors.New("user pack is not defined")

	// ErrGroupNotFound is returned when a user was not found.
	ErrGroupNotFound = errors.New("group not found")

	// ErrUserNotFound is returned when a user was not found.
	ErrUserNotFound = errors.New("user not found")

	// ErrProjectNotFound is returned when a user was not found.
	ErrProjectNotFound = errors.New("project not found")

	// ErrRunnerNotFound is returned when a runner was not found.
	ErrRunnerNotFound = errors.New("runner not found")

	// ErrCredentialNotFound is returned when a credential was not found.
	ErrCredentialNotFound = errors.New("credential not found")

	// ErrRepositoryNotFound is returned when a repository was not found.
	ErrRepositoryNotFound = errors.New("repository not found")

	// ErrInventoryNotFound is returned when a inventory was not found.
	ErrInventoryNotFound = errors.New("inventory not found")

	// ErrEnvironmentNotFound is returned when a environment was not found.
	ErrEnvironmentNotFound = errors.New("environment not found")

	// ErrEnvironmentValueNotFound is returned when a environment value was not found.
	ErrEnvironmentValueNotFound = errors.New("environment value not found")

	// ErrEnvironmentSecretNotFound is returned when a environment secret was not found.
	ErrEnvironmentSecretNotFound = errors.New("environment secret not found")

	// ErrTemplateNotFound is returned when a template was not found.
	ErrTemplateNotFound = errors.New("template not found")

	// ErrTemplateSurveyNotFound is returned when a template survey was not found.
	ErrTemplateSurveyNotFound = errors.New("template survey not found")

	// ErrTemplateValueNotFound is returned when a template value was not found.
	ErrTemplateValueNotFound = errors.New("template value not found")

	// ErrTemplateVaultNotFound is returned when a template vault was not found.
	ErrTemplateVaultNotFound = errors.New("template vault not found")

	// ErrScheduleNotFound is returned when a schedule was not found.
	ErrScheduleNotFound = errors.New("schedule not found")

	// ErrExecutionNotFound is returned when a execution was not found.
	ErrExecutionNotFound = errors.New("execution not found")

	// ErrTokenNotFound is returned when a token was not found.
	ErrTokenNotFound = errors.New("token not found")

	// ErrNoRunnerAvailable is returned when no idle runner can be claimed.
	ErrNoRunnerAvailable = errors.New("no runner available")
)
