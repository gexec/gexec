package model

import "time"

const (
	// GroupProjectOwnerPerm defines the permission for an owner on group projects.
	GroupProjectOwnerPerm = OwnerPerm

	// GroupProjectAdminPerm defines the permission for an admin on group projects.
	GroupProjectAdminPerm = AdminPerm

	// GroupProjectUserPerm defines the permission for an user on group projects.
	GroupProjectUserPerm = UserPerm
)

// GroupProject represents a group's relationship to a project, assembled
// from OpenFGA tuples rather than backed by its own database table.
type GroupProject struct {
	GroupID   string
	Group     *Group
	ProjectID string
	Project   *Project
	Perm      string
	CreatedAt time.Time
	UpdatedAt time.Time // set equal to CreatedAt — a tuple has one timestamp, not two
}
