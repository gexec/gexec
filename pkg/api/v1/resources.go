package v1

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/store"
	"github.com/go-chi/chi/v5"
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

// recordID returns the id of the loaded record of the given type, or the one
// of the path when it is none: a path may name a record by its slug, the
// relationship tuples always hold the id.
func (a *API) recordID(ctx context.Context, kind, fallback string) string {
	switch kind {
	case "project":
		if record := a.ProjectFromContext(ctx); record != nil {
			return record.ID
		}
	case "group":
		if record := a.GroupFromContext(ctx); record != nil {
			return record.ID
		}
	}

	return fallback
}

// resource describes how the record of one path parameter is loaded.
type resource struct {
	name     string
	key      contextKey
	notFound error
	load     func(ctx context.Context, id string) (any, error)
}

// resourceFor returns how to load the record a path parameter names. A runner
// below a project is scoped to it, a runner of the platform is not.
func (a *API) resourceFor(ctx context.Context, param string) (*resource, bool) {
	project := a.ProjectFromContext(ctx)
	environment := a.ProjectEnvironmentFromContext(ctx)
	template := a.ProjectTemplateFromContext(ctx)

	scoped := func(
		name string,
		key contextKey,
		notFound error,
		load func(ctx context.Context, project *model.Project, id string) (any, error),
	) (*resource, bool) {
		return &resource{
			name:     name,
			key:      key,
			notFound: notFound,
			load: func(ctx context.Context, id string) (any, error) {
				if project == nil {
					return nil, store.ErrProjectNotFound
				}

				return load(ctx, project, id)
			},
		}, true
	}

	switch param {
	case "project_id":
		return &resource{"project", projectContext, store.ErrProjectNotFound, func(ctx context.Context, id string) (any, error) {
			return a.storage.Projects.Show(ctx, id)
		}}, true
	case "execution_id":
		return scoped("execution", executionContext, store.ErrExecutionNotFound, func(ctx context.Context, project *model.Project, id string) (any, error) {
			return a.storage.Executions.Show(ctx, project, id)
		})
	case "schedule_id":
		return scoped("schedule", scheduleContext, store.ErrScheduleNotFound, func(ctx context.Context, project *model.Project, id string) (any, error) {
			return a.storage.Schedules.Show(ctx, project, id)
		})
	case "runner_id":
		if project == nil {
			return &resource{"runner", runnerContext, store.ErrRunnerNotFound, func(ctx context.Context, id string) (any, error) {
				return a.storage.Runners.Show(ctx, &model.Project{}, id)
			}}, true
		}

		return scoped("runner", runnerContext, store.ErrRunnerNotFound, func(ctx context.Context, project *model.Project, id string) (any, error) {
			return a.storage.Runners.Show(ctx, project, id)
		})
	case "credential_id":
		return scoped("credential", credentialContext, store.ErrCredentialNotFound, func(ctx context.Context, project *model.Project, id string) (any, error) {
			return a.storage.Credentials.Show(ctx, project, id)
		})
	case "inventory_id":
		return scoped("inventory", inventoryContext, store.ErrInventoryNotFound, func(ctx context.Context, project *model.Project, id string) (any, error) {
			return a.storage.Inventories.Show(ctx, project, id)
		})
	case "repository_id":
		return scoped("repository", repositoryContext, store.ErrRepositoryNotFound, func(ctx context.Context, project *model.Project, id string) (any, error) {
			return a.storage.Repositories.Show(ctx, project, id)
		})
	case "environment_id":
		return scoped("environment", environmentContext, store.ErrEnvironmentNotFound, func(ctx context.Context, project *model.Project, id string) (any, error) {
			return a.storage.Environments.Show(ctx, project, id)
		})
	case "secret_id":
		return &resource{"environment secret", environmentSecretContext, store.ErrEnvironmentSecretNotFound, func(ctx context.Context, id string) (any, error) {
			if environment == nil {
				return nil, store.ErrEnvironmentNotFound
			}

			return a.storage.Environments.ShowSecret(ctx, environment, id)
		}}, true
	case "value_id":
		return &resource{"environment value", environmentValueContext, store.ErrEnvironmentValueNotFound, func(ctx context.Context, id string) (any, error) {
			if environment == nil {
				return nil, store.ErrEnvironmentNotFound
			}

			return a.storage.Environments.ShowValue(ctx, environment, id)
		}}, true
	case "template_id":
		return scoped("template", templateContext, store.ErrTemplateNotFound, func(ctx context.Context, project *model.Project, id string) (any, error) {
			return a.storage.Templates.Show(ctx, project, id)
		})
	case "survey_id":
		return &resource{"template survey", templateSurveyContext, store.ErrTemplateSurveyNotFound, func(ctx context.Context, id string) (any, error) {
			if template == nil {
				return nil, store.ErrTemplateNotFound
			}

			return a.storage.Templates.ShowSurvey(ctx, template, id)
		}}, true
	case "vault_id":
		return &resource{"template vault", templateVaultContext, store.ErrTemplateVaultNotFound, func(ctx context.Context, id string) (any, error) {
			if template == nil {
				return nil, store.ErrTemplateNotFound
			}

			return a.storage.Templates.ShowVault(ctx, template, id)
		}}, true
	case "group_id":
		return &resource{"group", groupContext, store.ErrGroupNotFound, func(ctx context.Context, id string) (any, error) {
			return a.storage.Groups.Show(ctx, id)
		}}, true
	case "service_account_id":
		return &resource{"service account", serviceAccountContext, store.ErrUserNotFound, func(ctx context.Context, id string) (any, error) {
			return a.storage.Users.ShowServiceAccount(ctx, id)
		}}, true
	case "user_id":
		// User routes address people only, service accounts are reached
		// through their own routes and a user route answers 404 for them.
		return &resource{"user", userContext, store.ErrUserNotFound, func(ctx context.Context, id string) (any, error) {
			record, err := a.storage.Users.Show(ctx, id)

			if err == nil && record.Kind == model.UserKindService {
				return nil, store.ErrUserNotFound
			}

			return record, err
		}}, true
	}

	return nil, false
}

// Resources loads the records the path of an operation names, parent first,
// and puts them into the context for the handler. A record that is missing
// answers 404, a path parameter without a loader is not an error.
func (a *API) Resources(ctx context.Context, r *http.Request, op *Operation) (context.Context, int, string) {
	for _, param := range op.Params {
		res, ok := a.resourceFor(ctx, param)

		if !ok {
			continue
		}

		id := chi.URLParam(r, param)
		record, err := res.load(ctx, id)

		if err != nil {
			if errors.Is(err, res.notFound) {
				return ctx, http.StatusNotFound, "Failed to find " + res.name
			}

			if isNotFound(err) {
				return ctx, http.StatusNotFound, "Failed to find the resource"
			}

			slog.Error(
				"Failed to load "+res.name,
				slog.Any("error", err),
				slog.String("operation", op.ID),
				slog.String("param", param),
			)

			return ctx, http.StatusInternalServerError, "Failed to load " + res.name
		}

		ctx = context.WithValue(ctx, res.key, record)
	}

	return ctx, 0, ""
}

// isNotFound reports whether the error is one of the not found errors of the
// parents of a record.
func isNotFound(err error) bool {
	return errors.Is(err, store.ErrProjectNotFound) ||
		errors.Is(err, store.ErrEnvironmentNotFound) ||
		errors.Is(err, store.ErrTemplateNotFound)
}
