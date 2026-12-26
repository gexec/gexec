package model

import "time"

const (
	// UserProjectOwnerPerm defines the permission for an owner on user projects.
	UserProjectOwnerPerm = OwnerPerm

	// UserProjectAdminPerm defines the permission for an admin on user projects.
	UserProjectAdminPerm = AdminPerm

	// UserProjectUserPerm defines the permission for an user on user projects.
	UserProjectUserPerm = UserPerm
)

// UserProject represents a user's relationship to a project, assembled from
// OpenFGA tuples rather than backed by its own database table.
type UserProject struct {
	UserID    string
	User      *User
	ProjectID string
	Project   *Project
	Perm      string
	CreatedAt time.Time
	UpdatedAt time.Time // set equal to CreatedAt — a tuple has one timestamp, not two
}
