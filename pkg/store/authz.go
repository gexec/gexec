package store

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/gexec/gexec/pkg/authz"
	"github.com/gexec/gexec/pkg/model"
)

// authzRelations lists every relation a direct assignment can hold, in the
// tiered order owner > admin > user.
var authzRelations = []string{model.OwnerPerm, model.AdminPerm, model.UserPerm}

// authzObject builds an OpenFGA object reference for a kind ("group" or
// "project") and id.
func authzObject(kind, id string) string {
	return kind + ":" + id
}

// authzUserSubject builds an OpenFGA subject reference for a user.
func authzUserSubject(id string) string {
	return "user:" + id
}

// authzGroupSubject builds an OpenFGA subject reference for "any member of
// this group" (the group's own "user" relation, which — thanks to the
// owner/admin/user union chain in the model — includes owners and admins of
// the group too).
func authzGroupSubject(id string) string {
	return "group:" + id + "#user"
}

// parseID extracts the id portion of an object or subject reference
// ("kind:id" or "kind:id#relation").
func parseID(ref string) string {
	id := ref

	if i := strings.IndexByte(id, ':'); i != -1 {
		id = id[i+1:]
	}

	if i := strings.IndexByte(id, '#'); i != -1 {
		id = id[:i]
	}

	return id
}

// authzAssignmentFor returns the tuple assigning subject to object, if any.
// undecidable marks the failure of an authorization read as one the caller
// must answer with "unavailable" instead of an empty result.
func undecidable(err error) error {
	return fmt.Errorf("%w: %w", authz.ErrUndecidable, err)
}

func authzAssignmentFor(ctx context.Context, checker authz.Checker, object, subject string) (authz.TupleKey, bool, error) {
	tuples, err := checker.Read(ctx, object, authzRelations...)

	if err != nil {
		return authz.TupleKey{}, false, err
	}

	for _, tuple := range tuples {
		if tuple.Subject == subject {
			return tuple, true, nil
		}
	}

	return authz.TupleKey{}, false, nil
}

// authzWriteAssignment sets subject's perm on object. An OpenFGA tuple's
// relation can't be updated in place, so when a different assignment
// already exists it's deleted first and the new one written in its place;
// when attaching fresh (no existing assignment), it just writes.
func authzWriteAssignment(ctx context.Context, checker authz.Checker, object, subject, perm string) error {
	existing, found, err := authzAssignmentFor(ctx, checker, object, subject)

	if err != nil {
		return err
	}

	if found {
		if existing.Relation == perm {
			return nil
		}

		if err := checker.Delete(ctx, existing); err != nil {
			return err
		}
	}

	return checker.Write(ctx, authz.TupleKey{
		Object:   object,
		Relation: perm,
		Subject:  subject,
	})
}

// authzRemoveAssignment removes whatever assignment subject currently holds
// on object, if any.
func authzRemoveAssignment(ctx context.Context, checker authz.Checker, object, subject string) error {
	existing, found, err := authzAssignmentFor(ctx, checker, object, subject)

	if err != nil {
		return err
	}

	if !found {
		return nil
	}

	return checker.Delete(ctx, existing)
}

// authzDeleteObject strips every tuple related to a deleted object, in both
// directions: tuples where it is the object itself (its own management
// assignments), and — for kinds that can be used as a subject elsewhere,
// named via reverseCheckKinds — tuples on other object types where it
// appears as a subject (e.g. a deleted group's project memberships). This
// replaces the DB-level ON DELETE CASCADE the old relational tables relied
// on, which no longer applies.
func authzDeleteObject(ctx context.Context, checker authz.Checker, kind, id string, reverseCheckKinds ...string) error {
	object := authzObject(kind, id)

	tuples, err := checker.Read(ctx, object, authzRelations...)

	if err != nil {
		return err
	}

	if len(tuples) > 0 {
		if err := checker.Delete(ctx, tuples...); err != nil {
			return err
		}
	}

	if len(reverseCheckKinds) == 0 {
		return nil
	}

	var subject string

	switch kind {
	case "group":
		subject = authzGroupSubject(id)
	case "user":
		subject = authzUserSubject(id)
	default:
		return nil
	}

	for _, reverseKind := range reverseCheckKinds {
		reverseTuples, err := checker.ReadByUser(ctx, subject, reverseKind, authzRelations...)

		if err != nil {
			return err
		}

		if len(reverseTuples) > 0 {
			if err := checker.Delete(ctx, reverseTuples...); err != nil {
				return err
			}
		}
	}

	return nil
}

// assembleUserGroups turns tuples into UserGroup DTOs. Exactly one of
// knownUser/knownGroup must be set: the already-known side of the
// relationship, while the other side is resolved per-tuple via Show.
func assembleUserGroups(ctx context.Context, client *Store, tuples []authz.TupleKey, knownUser *model.User, knownGroup *model.Group) ([]*model.UserGroup, error) {
	records := make([]*model.UserGroup, 0, len(tuples))

	for _, tuple := range tuples {
		record := &model.UserGroup{
			Perm:      tuple.Relation,
			CreatedAt: tuple.CreatedAt,
			UpdatedAt: tuple.CreatedAt,
		}

		if knownUser != nil {
			record.User = knownUser
			record.UserID = knownUser.ID
			record.GroupID = parseID(tuple.Object)

			group, err := client.Groups.Show(ctx, record.GroupID)

			if err != nil {
				return nil, err
			}

			record.Group = group
		} else {
			record.Group = knownGroup
			record.GroupID = knownGroup.ID
			record.UserID = parseID(tuple.Subject)

			user, err := client.Users.Show(ctx, record.UserID)

			if err != nil {
				return nil, err
			}

			record.User = user
		}

		records = append(records, record)
	}

	return records, nil
}

// assembleUserProjects turns tuples into UserProject DTOs, mirroring
// assembleUserGroups. The tuples passed in must already be filtered to
// direct user subjects (not group#user subjects) by the caller.
func assembleUserProjects(ctx context.Context, client *Store, tuples []authz.TupleKey, knownUser *model.User, knownProject *model.Project) ([]*model.UserProject, error) {
	records := make([]*model.UserProject, 0, len(tuples))

	for _, tuple := range tuples {
		record := &model.UserProject{
			Perm:      tuple.Relation,
			CreatedAt: tuple.CreatedAt,
			UpdatedAt: tuple.CreatedAt,
		}

		if knownUser != nil {
			record.User = knownUser
			record.UserID = knownUser.ID
			record.ProjectID = parseID(tuple.Object)

			project, err := client.Projects.Show(ctx, record.ProjectID)

			if err != nil {
				return nil, err
			}

			record.Project = project
		} else {
			record.Project = knownProject
			record.ProjectID = knownProject.ID
			record.UserID = parseID(tuple.Subject)

			user, err := client.Users.Show(ctx, record.UserID)

			if err != nil {
				return nil, err
			}

			record.User = user
		}

		records = append(records, record)
	}

	return records, nil
}

// assembleGroupProjects turns tuples into GroupProject DTOs, mirroring
// assembleUserGroups. The tuples passed in must already be filtered to
// group#user subjects (not direct user subjects) by the caller.
func assembleGroupProjects(ctx context.Context, client *Store, tuples []authz.TupleKey, knownGroup *model.Group, knownProject *model.Project) ([]*model.GroupProject, error) {
	records := make([]*model.GroupProject, 0, len(tuples))

	for _, tuple := range tuples {
		record := &model.GroupProject{
			Perm:      tuple.Relation,
			CreatedAt: tuple.CreatedAt,
			UpdatedAt: tuple.CreatedAt,
		}

		if knownGroup != nil {
			record.Group = knownGroup
			record.GroupID = knownGroup.ID
			record.ProjectID = parseID(tuple.Object)

			project, err := client.Projects.Show(ctx, record.ProjectID)

			if err != nil {
				return nil, err
			}

			record.Project = project
		} else {
			record.Project = knownProject
			record.ProjectID = knownProject.ID
			record.GroupID = parseID(tuple.Subject)

			group, err := client.Groups.Show(ctx, record.GroupID)

			if err != nil {
				return nil, err
			}

			record.Group = group
		}

		records = append(records, record)
	}

	return records, nil
}

// onlyUserSubjects filters tuples to those whose subject is a direct user
// (not a group#user subject), for callers listing a project's direct user
// assignments separately from its group assignments.
func onlyUserSubjects(tuples []authz.TupleKey) []authz.TupleKey {
	filtered := make([]authz.TupleKey, 0, len(tuples))

	for _, tuple := range tuples {
		if !strings.HasPrefix(tuple.Subject, "group:") {
			filtered = append(filtered, tuple)
		}
	}

	return filtered
}

// onlyGroupSubjects filters tuples to those whose subject is a group#user
// subject, mirroring onlyUserSubjects.
func onlyGroupSubjects(tuples []authz.TupleKey) []authz.TupleKey {
	filtered := make([]authz.TupleKey, 0, len(tuples))

	for _, tuple := range tuples {
		if strings.HasPrefix(tuple.Subject, "group:") {
			filtered = append(filtered, tuple)
		}
	}

	return filtered
}

// sortSlice sorts items in place by a string key extracted via keyFn,
// case-insensitively, replacing what used to be a SQL ORDER BY now that
// these lists are assembled from tuples instead of queried from a table.
func sortSlice[T any](items []T, desc bool, keyFn func(T) string) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := strings.ToLower(keyFn(items[i])), strings.ToLower(keyFn(items[j]))

		if desc {
			return a > b
		}

		return a < b
	})
}

// paginateSlice applies an in-memory offset/limit window, replacing what
// used to be a SQL LIMIT/OFFSET now that these lists are assembled from
// tuples instead of queried from a table.
func paginateSlice[T any](items []T, limit, offset int64) []T {
	total := int64(len(items))

	if offset > 0 {
		if offset >= total {
			return []T{}
		}

		items = items[offset:]
	}

	if limit > 0 && limit < int64(len(items)) {
		items = items[:limit]
	}

	return items
}
