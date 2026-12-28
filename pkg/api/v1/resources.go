package v1

import (
	"context"
	"errors"

	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/store"
)

// PlatformObject is the object of the rules that only platform admins pass.
const PlatformObject = "platform:gexec"

// ruleObjectTypes are the record types a rule may name and their relations,
// the types of the authorization model.
var ruleObjectTypes = map[string][]string{
	"project": {model.OwnerPerm, model.AdminPerm, model.UserPerm},
	"group":   {model.OwnerPerm, model.AdminPerm, model.UserPerm},
}

// mutatingReads are operations that change state although they are GETs.
var mutatingReads = map[string]bool{
	"PurgeProjectExecution": true,
}

// lookupOf adapts the show of a store, which finds a record by id or slug, to
// a Lookup: the record found must carry the value as id or as slug, so a slug
// that looks like an id never answers for an id. A type without a slug
// (slugOf nil) is reachable by id only.
func lookupOf[T any](
	missing error,
	show func(ctx context.Context, value string) (*T, error),
	idOf func(*T) string,
	slugOf func(*T) string,
) Lookup {
	return recordLookup[T]{missing: missing, show: show, idOf: idOf, slugOf: slugOf}
}

type recordLookup[T any] struct {
	missing error
	show    func(ctx context.Context, value string) (*T, error)
	idOf    func(*T) string
	slugOf  func(*T) string
}

func (l recordLookup[T]) find(ctx context.Context, value string, of func(*T) string) (any, string, error) {
	if of == nil {
		return nil, "", l.missing
	}

	record, err := l.show(ctx, value)

	if err != nil {
		return nil, "", err
	}

	if of(record) != value {
		return nil, "", l.missing
	}

	return record, l.idOf(record), nil
}

func (l recordLookup[T]) ByID(ctx context.Context, id string) (any, string, error) {
	return l.find(ctx, id, l.idOf)
}

func (l recordLookup[T]) BySlug(ctx context.Context, slug string) (any, string, error) {
	return l.find(ctx, slug, l.slugOf)
}

// resources is the table of this repository: which path parameter names which
// record, under which object type the relations are asked and how the record
// is found, below its parents. A type without a slug is reachable by id only.
func (a *API) resources() []Resource {
	// below makes the lookup of a record that belongs to a parent, without the
	// parent in the path there is nothing to find.
	project := func(ctx context.Context) (*model.Project, error) {
		if record := a.ProjectFromContext(ctx); record != nil {
			return record, nil
		}

		return nil, store.ErrProjectNotFound
	}

	environment := func(ctx context.Context) (*model.Environment, error) {
		if record := a.ProjectEnvironmentFromContext(ctx); record != nil {
			return record, nil
		}

		return nil, store.ErrEnvironmentNotFound
	}

	template := func(ctx context.Context) (*model.Template, error) {
		if record := a.ProjectTemplateFromContext(ctx); record != nil {
			return record, nil
		}

		return nil, store.ErrTemplateNotFound
	}

	// failing is the lookup of a record whose parent is missing.
	failing := func(missing error) Lookup {
		return lookupOf(missing, func(context.Context, string) (*model.Project, error) {
			return nil, missing
		}, func(*model.Project) string { return "" }, nil)
	}

	return []Resource{
		{
			Param: "project_id", Kind: "project", Name: "project", Key: projectContext, Missing: store.ErrProjectNotFound,
			Lookup: func(context.Context) Lookup {
				return lookupOf(store.ErrProjectNotFound, a.storage.Projects.Show,
					func(r *model.Project) string { return r.ID }, func(r *model.Project) string { return r.Slug })
			},
		},
		{
			Param: "execution_id", Name: "execution", Key: executionContext, Missing: store.ErrExecutionNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := project(ctx)

				if err != nil {
					return failing(store.ErrExecutionNotFound)
				}

				return lookupOf(store.ErrExecutionNotFound,
					func(ctx context.Context, v string) (*model.Execution, error) {
						return a.storage.Executions.Show(ctx, parent, v)
					},
					func(r *model.Execution) string { return r.ID }, nil)
			},
		},
		{
			Param: "schedule_id", Name: "schedule", Key: scheduleContext, Missing: store.ErrScheduleNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := project(ctx)

				if err != nil {
					return failing(store.ErrScheduleNotFound)
				}

				return lookupOf(store.ErrScheduleNotFound,
					func(ctx context.Context, v string) (*model.Schedule, error) {
						return a.storage.Schedules.Show(ctx, parent, v)
					},
					func(r *model.Schedule) string { return r.ID }, func(r *model.Schedule) string { return r.Slug })
			},
		},
		{
			// A runner below a project is scoped to it, a runner of the
			// platform is not.
			Param: "runner_id", Name: "runner", Key: runnerContext, Missing: store.ErrRunnerNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent := a.ProjectFromContext(ctx)

				if parent == nil {
					parent = &model.Project{}
				}

				return lookupOf(store.ErrRunnerNotFound,
					func(ctx context.Context, v string) (*model.Runner, error) {
						return a.storage.Runners.Show(ctx, parent, v)
					},
					func(r *model.Runner) string { return r.ID }, func(r *model.Runner) string { return r.Slug })
			},
		},
		{
			Param: "credential_id", Name: "credential", Key: credentialContext, Missing: store.ErrCredentialNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := project(ctx)

				if err != nil {
					return failing(store.ErrCredentialNotFound)
				}

				return lookupOf(store.ErrCredentialNotFound,
					func(ctx context.Context, v string) (*model.Credential, error) {
						return a.storage.Credentials.Show(ctx, parent, v)
					},
					func(r *model.Credential) string { return r.ID }, func(r *model.Credential) string { return r.Slug })
			},
		},
		{
			Param: "inventory_id", Name: "inventory", Key: inventoryContext, Missing: store.ErrInventoryNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := project(ctx)

				if err != nil {
					return failing(store.ErrInventoryNotFound)
				}

				return lookupOf(store.ErrInventoryNotFound,
					func(ctx context.Context, v string) (*model.Inventory, error) {
						return a.storage.Inventories.Show(ctx, parent, v)
					},
					func(r *model.Inventory) string { return r.ID }, func(r *model.Inventory) string { return r.Slug })
			},
		},
		{
			Param: "repository_id", Name: "repository", Key: repositoryContext, Missing: store.ErrRepositoryNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := project(ctx)

				if err != nil {
					return failing(store.ErrRepositoryNotFound)
				}

				return lookupOf(store.ErrRepositoryNotFound,
					func(ctx context.Context, v string) (*model.Repository, error) {
						return a.storage.Repositories.Show(ctx, parent, v)
					},
					func(r *model.Repository) string { return r.ID }, func(r *model.Repository) string { return r.Slug })
			},
		},
		{
			Param: "environment_id", Name: "environment", Key: environmentContext, Missing: store.ErrEnvironmentNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := project(ctx)

				if err != nil {
					return failing(store.ErrEnvironmentNotFound)
				}

				return lookupOf(store.ErrEnvironmentNotFound,
					func(ctx context.Context, v string) (*model.Environment, error) {
						return a.storage.Environments.Show(ctx, parent, v)
					},
					func(r *model.Environment) string { return r.ID }, func(r *model.Environment) string { return r.Slug })
			},
		},
		{
			Param: "secret_id", Name: "environment secret", Key: environmentSecretContext, Missing: store.ErrEnvironmentSecretNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := environment(ctx)

				if err != nil {
					return failing(store.ErrEnvironmentSecretNotFound)
				}

				return lookupOf(store.ErrEnvironmentSecretNotFound,
					func(ctx context.Context, v string) (*model.EnvironmentSecret, error) {
						return a.storage.Environments.ShowSecret(ctx, parent, v)
					},
					func(r *model.EnvironmentSecret) string { return r.ID }, nil)
			},
		},
		{
			Param: "value_id", Name: "environment value", Key: environmentValueContext, Missing: store.ErrEnvironmentValueNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := environment(ctx)

				if err != nil {
					return failing(store.ErrEnvironmentValueNotFound)
				}

				return lookupOf(store.ErrEnvironmentValueNotFound,
					func(ctx context.Context, v string) (*model.EnvironmentValue, error) {
						return a.storage.Environments.ShowValue(ctx, parent, v)
					},
					func(r *model.EnvironmentValue) string { return r.ID }, nil)
			},
		},
		{
			Param: "template_id", Name: "template", Key: templateContext, Missing: store.ErrTemplateNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := project(ctx)

				if err != nil {
					return failing(store.ErrTemplateNotFound)
				}

				return lookupOf(store.ErrTemplateNotFound,
					func(ctx context.Context, v string) (*model.Template, error) {
						return a.storage.Templates.Show(ctx, parent, v)
					},
					func(r *model.Template) string { return r.ID }, func(r *model.Template) string { return r.Slug })
			},
		},
		{
			Param: "survey_id", Name: "template survey", Key: templateSurveyContext, Missing: store.ErrTemplateSurveyNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := template(ctx)

				if err != nil {
					return failing(store.ErrTemplateSurveyNotFound)
				}

				return lookupOf(store.ErrTemplateSurveyNotFound,
					func(ctx context.Context, v string) (*model.TemplateSurvey, error) {
						return a.storage.Templates.ShowSurvey(ctx, parent, v)
					},
					func(r *model.TemplateSurvey) string { return r.ID }, nil)
			},
		},
		{
			Param: "vault_id", Name: "template vault", Key: templateVaultContext, Missing: store.ErrTemplateVaultNotFound,
			Lookup: func(ctx context.Context) Lookup {
				parent, err := template(ctx)

				if err != nil {
					return failing(store.ErrTemplateVaultNotFound)
				}

				return lookupOf(store.ErrTemplateVaultNotFound,
					func(ctx context.Context, v string) (*model.TemplateVault, error) {
						return a.storage.Templates.ShowVault(ctx, parent, v)
					},
					func(r *model.TemplateVault) string { return r.ID }, nil)
			},
		},
		{
			Param: "group_id", Kind: "group", Name: "group", Key: groupContext, Missing: store.ErrGroupNotFound,
			Lookup: func(context.Context) Lookup {
				return lookupOf(store.ErrGroupNotFound, a.storage.Groups.Show,
					func(r *model.Group) string { return r.ID }, func(r *model.Group) string { return r.Slug })
			},
		},
		{
			// Service accounts are reached through their own routes only,
			// their username is their slug.
			Param: "service_account_id", Name: "service account", Key: serviceAccountContext, Missing: store.ErrUserNotFound,
			Lookup: func(context.Context) Lookup {
				return lookupOf(store.ErrUserNotFound, a.storage.Users.ShowServiceAccount,
					func(r *model.User) string { return r.ID }, func(r *model.User) string { return r.Username })
			},
		},
		{
			// User routes address people only, a service account is unknown
			// there. The username is the slug of a user.
			Param: "user_id", Name: "user", Key: userContext, Missing: store.ErrUserNotFound,
			Lookup: func(context.Context) Lookup {
				return lookupOf(store.ErrUserNotFound,
					func(ctx context.Context, v string) (*model.User, error) {
						record, err := a.storage.Users.Show(ctx, v)

						if err == nil && record.Kind == model.UserKindService {
							return nil, store.ErrUserNotFound
						}

						return record, err
					},
					func(r *model.User) string { return r.ID }, func(r *model.User) string { return r.Username })
			},
		},
	}
}

// isNotFound reports whether the error is one of the not found errors of the
// parents of a record.
func isNotFound(err error) bool {
	return errors.Is(err, store.ErrProjectNotFound) ||
		errors.Is(err, store.ErrEnvironmentNotFound) ||
		errors.Is(err, store.ErrTemplateNotFound)
}
