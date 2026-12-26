package model

import "time"

const (
	// UserGroupOwnerPerm defines the permission for an owner on user groups.
	UserGroupOwnerPerm = OwnerPerm

	// UserGroupAdminPerm defines the permission for an admin on user groups.
	UserGroupAdminPerm = AdminPerm

	// UserGroupUserPerm defines the permission for an user on user groups.
	UserGroupUserPerm = UserPerm
)

// UserGroup represents a user's relationship to a group, assembled from
// OpenFGA tuples rather than backed by its own database table.
type UserGroup struct {
	UserID    string
	User      *User
	GroupID   string
	Group     *Group
	Perm      string
	CreatedAt time.Time
	UpdatedAt time.Time // set equal to CreatedAt — a tuple has one timestamp, not two
}
