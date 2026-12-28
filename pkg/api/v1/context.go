package v1

import (
	"context"

	"github.com/gexec/gexec/pkg/model"
)

// contextKey provides a type for use with context.WithValue.
type contextKey string

const (
	projectContext           contextKey = "project"
	executionContext         contextKey = "execution"
	scheduleContext          contextKey = "schedule"
	runnerContext            contextKey = "runner"
	credentialContext        contextKey = "credential"
	inventoryContext         contextKey = "inventory"
	repositoryContext        contextKey = "repository"
	environmentContext       contextKey = "environment"
	environmentSecretContext contextKey = "environment_secret"
	environmentValueContext  contextKey = "environment_value"
	templateContext          contextKey = "template"
	templateSurveyContext    contextKey = "template_survey"
	templateVaultContext     contextKey = "template_vault"
	groupContext             contextKey = "group"
	userContext              contextKey = "user"
	serviceAccountContext    contextKey = "service_account"
)

// ProjectFromContext is used to get the requested project from the context.
func (a *API) ProjectFromContext(ctx context.Context) *model.Project {
	record, ok := ctx.Value(projectContext).(*model.Project)

	if !ok {
		return nil
	}

	return record
}

// ProjectExecutionFromContext is used to get the requested execution from the context.
func (a *API) ProjectExecutionFromContext(ctx context.Context) *model.Execution {
	record, ok := ctx.Value(executionContext).(*model.Execution)

	if !ok {
		return nil
	}

	return record
}

// ProjectScheduleFromContext is used to get the requested schedule from the context.
func (a *API) ProjectScheduleFromContext(ctx context.Context) *model.Schedule {
	record, ok := ctx.Value(scheduleContext).(*model.Schedule)

	if !ok {
		return nil
	}

	return record
}

// ProjectRunnerFromContext is used to get the requested runner from the context.
func (a *API) ProjectRunnerFromContext(ctx context.Context) *model.Runner {
	record, ok := ctx.Value(runnerContext).(*model.Runner)

	if !ok {
		return nil
	}

	return record
}

// ProjectCredentialFromContext is used to get the requested credential from the context.
func (a *API) ProjectCredentialFromContext(ctx context.Context) *model.Credential {
	record, ok := ctx.Value(credentialContext).(*model.Credential)

	if !ok {
		return nil
	}

	return record
}

// ProjectInventoryFromContext is used to get the requested inventory from the context.
func (a *API) ProjectInventoryFromContext(ctx context.Context) *model.Inventory {
	record, ok := ctx.Value(inventoryContext).(*model.Inventory)

	if !ok {
		return nil
	}

	return record
}

// ProjectRepositoryFromContext is used to get the requested repository from the context.
func (a *API) ProjectRepositoryFromContext(ctx context.Context) *model.Repository {
	record, ok := ctx.Value(repositoryContext).(*model.Repository)

	if !ok {
		return nil
	}

	return record
}

// ProjectEnvironmentFromContext is used to get the requested environment from the context.
func (a *API) ProjectEnvironmentFromContext(ctx context.Context) *model.Environment {
	record, ok := ctx.Value(environmentContext).(*model.Environment)

	if !ok {
		return nil
	}

	return record
}

// ProjectEnvironmentSecretFromContext is used to get the requested environment secret from the context.
func (a *API) ProjectEnvironmentSecretFromContext(ctx context.Context) *model.EnvironmentSecret {
	record, ok := ctx.Value(environmentSecretContext).(*model.EnvironmentSecret)

	if !ok {
		return nil
	}

	return record
}

// ProjectEnvironmentValueFromContext is used to get the requested environment value from the context.
func (a *API) ProjectEnvironmentValueFromContext(ctx context.Context) *model.EnvironmentValue {
	record, ok := ctx.Value(environmentValueContext).(*model.EnvironmentValue)

	if !ok {
		return nil
	}

	return record
}

// ProjectTemplateFromContext is used to get the requested template from the context.
func (a *API) ProjectTemplateFromContext(ctx context.Context) *model.Template {
	record, ok := ctx.Value(templateContext).(*model.Template)

	if !ok {
		return nil
	}

	return record
}

// ProjectTemplateSurveyFromContext is used to get the requested template survey from the context.
func (a *API) ProjectTemplateSurveyFromContext(ctx context.Context) *model.TemplateSurvey {
	record, ok := ctx.Value(templateSurveyContext).(*model.TemplateSurvey)

	if !ok {
		return nil
	}

	return record
}

// ProjectTemplateVaultFromContext is used to get the requested template vault from the context.
func (a *API) ProjectTemplateVaultFromContext(ctx context.Context) *model.TemplateVault {
	record, ok := ctx.Value(templateVaultContext).(*model.TemplateVault)

	if !ok {
		return nil
	}

	return record
}

// GlobalRunnerFromContext is used to get the requested runner from the context.
func (a *API) GlobalRunnerFromContext(ctx context.Context) *model.Runner {
	record, ok := ctx.Value(runnerContext).(*model.Runner)

	if !ok {
		return nil
	}

	return record
}

// GroupFromContext is used to get the requested group from the context.
func (a *API) GroupFromContext(ctx context.Context) *model.Group {
	record, ok := ctx.Value(groupContext).(*model.Group)

	if !ok {
		return nil
	}

	return record
}

// ServiceAccountFromContext is used to get the requested service account from the context.
func (a *API) ServiceAccountFromContext(ctx context.Context) *model.User {
	record, ok := ctx.Value(serviceAccountContext).(*model.User)

	if !ok {
		return nil
	}

	return record
}

// UserFromContext is used to get the requested user from the context.
func (a *API) UserFromContext(ctx context.Context) *model.User {
	record, ok := ctx.Value(userContext).(*model.User)

	if !ok {
		return nil
	}

	return record
}
