package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/secret"
)

const (
	// DemoPassword is the password assigned to every demo user.
	DemoPassword = "p455w0rd"

	// DemoRunnerToken is the well-known token of the runner created for the
	// first demo project, so a local runner can connect right away. It must
	// never be used outside of demo and development setups.
	DemoRunnerToken = "d3m0-runn3r-t0k3n-d3m0-runn3r-t0k3n"

	// DemoRepository is the repository backing the demo templates.
	DemoRepository = "https://github.com/gexec/gexec-demo.git"
)

var (
	// ErrDemoExists is returned if the demo data has already been bootstrapped.
	ErrDemoExists = errors.New("demo data already exists")
)

type demoUser struct {
	username string
	fullname string
	email    string
	admin    bool
	active   bool
}

type demoGroup struct {
	name  string
	users map[string]string
}

type demoProject struct {
	name   string
	users  map[string]string
	groups map[string]string
}

type demoRun struct {
	template string
	status   model.ExecutionStatus
	age      time.Duration
	debug    bool
	limit    string
	branch   string
}

var (
	demoUsers = []demoUser{
		{"alice", "Alice Anderson", "alice@example.com", true, true},
		{"bob", "Bob Brown", "bob@example.com", false, true},
		{"carol", "Carol Clark", "carol@example.com", false, true},
		{"dave", "Dave Davis", "dave@example.com", false, false},
	}

	demoGroups = []demoGroup{
		{"Operators", map[string]string{"alice": "admin", "bob": "user"}},
		{"Developers", map[string]string{"bob": "admin", "carol": "user"}},
		{"Auditors", map[string]string{"dave": "user"}},
	}

	demoProjects = []demoProject{
		{
			name:   "Demo",
			users:  map[string]string{"alice": "admin", "bob": "user"},
			groups: map[string]string{"operators": "admin", "auditors": "user"},
		},
		{
			name:   "Sandbox",
			users:  map[string]string{"carol": "admin"},
			groups: map[string]string{"developers": "user"},
		},
	}

	demoRuns = []demoRun{
		{"ping-site", model.ExecutionStatusSuccess, 72 * time.Hour, false, "", ""},
		{"ping-site", model.ExecutionStatusSuccess, 48 * time.Hour, false, "localhost", "master"},
		{"ping-site", model.ExecutionStatusFailure, 26 * time.Hour, true, "", ""},
		{"opentofu-file", model.ExecutionStatusSuccess, 24 * time.Hour, false, "", ""},
		{"terraform-file", model.ExecutionStatusFailure, 5 * time.Hour, false, "", ""},
		{"terraform-file", model.ExecutionStatusStopped, 3 * time.Hour, false, "", ""},
		{"ping-site", model.ExecutionStatusRunning, 4 * time.Minute, false, "", ""},
		{"opentofu-file", model.ExecutionStatusWaiting, time.Minute, false, "", ""},
	}
)

// Demo bootstraps the database with demo data covering all entities: users,
// groups, memberships, projects with their credentials, repositories,
// inventories, environments, templates, surveys, vaults, schedules, runners,
// executions with their output and the resulting events. Everything is
// created through the regular store methods on behalf of the given admin, so
// authorization tuples are written as well. It is a no-op returning
// ErrDemoExists if the demo project is already present.
func (s *Store) Demo(ctx context.Context, admin *model.User) error {
	previous := s.principal
	s.principal = admin

	defer func() { s.principal = previous }()

	if _, err := s.Projects.Show(ctx, "demo"); err == nil {
		return ErrDemoExists
	} else if !errors.Is(err, ErrProjectNotFound) {
		return err
	}

	users, err := s.demoUsers(ctx)

	if err != nil {
		return fmt.Errorf("failed to create demo users: %w", err)
	}

	groups, err := s.demoGroups(ctx, users)

	if err != nil {
		return fmt.Errorf("failed to create demo groups: %w", err)
	}

	for _, row := range demoProjects {
		project, err := s.Projects.Create(ctx, &model.Project{
			Name: row.name,
			Demo: true,
		})

		if err != nil {
			return fmt.Errorf("failed to create demo project %s: %w", row.name, err)
		}

		for username, perm := range row.users {
			if err := s.Projects.AttachUser(ctx, model.UserProjectParams{
				UserID:    users[username].ID,
				ProjectID: project.ID,
				Perm:      perm,
			}); err != nil {
				return fmt.Errorf("failed to attach user %s: %w", username, err)
			}
		}

		for slug, perm := range row.groups {
			if err := s.Projects.AttachGroup(ctx, model.GroupProjectParams{
				GroupID:   groups[slug].ID,
				ProjectID: project.ID,
				Perm:      perm,
			}); err != nil {
				return fmt.Errorf("failed to attach group %s: %w", slug, err)
			}
		}

		if err := s.demoContent(ctx, project); err != nil {
			return fmt.Errorf("failed to fill demo project %s: %w", row.name, err)
		}
	}

	return nil
}

func (s *Store) demoUsers(ctx context.Context) (map[string]*model.User, error) {
	result := make(map[string]*model.User, len(demoUsers))

	for _, row := range demoUsers {
		record, err := s.Users.Show(ctx, row.username)

		if err == nil {
			result[row.username] = record

			continue
		}

		if !errors.Is(err, ErrUserNotFound) {
			return nil, err
		}

		record, err = s.Users.Create(ctx, &model.User{
			Username: row.username,
			Password: DemoPassword,
			Email:    row.email,
			Fullname: row.fullname,
			Admin:    row.admin,
			Active:   row.active,
		})

		if err != nil {
			return nil, err
		}

		result[row.username] = record
	}

	return result, nil
}

func (s *Store) demoGroups(ctx context.Context, users map[string]*model.User) (map[string]*model.Group, error) {
	result := make(map[string]*model.Group, len(demoGroups))

	for _, row := range demoGroups {
		slug := strings.ToLower(row.name)
		record, err := s.Groups.Show(ctx, slug)

		if errors.Is(err, ErrGroupNotFound) {
			record, err = s.Groups.Create(ctx, &model.Group{
				Name: row.name,
			})
		}

		if err != nil {
			return nil, err
		}

		for username, perm := range row.users {
			if err := s.Groups.AttachUser(ctx, model.UserGroupParams{
				UserID:  users[username].ID,
				GroupID: record.ID,
				Perm:    perm,
			}); err != nil && !errors.Is(err, ErrAlreadyAssigned) {
				return nil, err
			}
		}

		result[slug] = record
	}

	return result, nil
}

// demoContent extends the base demo content created by Projects.Create with
// surveys, vaults, schedules, a runner and a history of executions.
func (s *Store) demoContent(ctx context.Context, project *model.Project) error {
	ping, err := s.Templates.Show(ctx, project, "ping-site")

	if err != nil {
		return err
	}

	vault, err := s.Credentials.Show(ctx, project, "vault")

	if err != nil {
		return err
	}

	if _, err := s.Templates.CreateSurvey(ctx, ping, &model.TemplateSurvey{
		TemplateID:  ping.ID,
		Name:        "target",
		Title:       "Target host",
		Description: "Host that should be pinged by the playbook",
		Kind:        "string",
		Required:    true,
	}); err != nil {
		return err
	}

	if _, err := s.Templates.CreateSurvey(ctx, ping, &model.TemplateSurvey{
		TemplateID:  ping.ID,
		Name:        "stage",
		Title:       "Stage",
		Description: "Stage to run against",
		Kind:        "enum",
		Values: []*model.TemplateValue{
			{Name: "Development", Value: "development"},
			{Name: "Staging", Value: "staging"},
			{Name: "Production", Value: "production"},
		},
	}); err != nil {
		return err
	}

	if _, err := s.Templates.CreateVault(ctx, ping, &model.TemplateVault{
		TemplateID:   ping.ID,
		Name:         "default",
		Kind:         "password",
		CredentialID: vault.ID,
	}); err != nil {
		return err
	}

	for _, row := range []*model.Schedule{
		{TemplateID: ping.ID, Name: "Nightly ping", Cron: "0 2 * * *", Active: true},
		{TemplateID: ping.ID, Name: "Hourly ping", Cron: "0 * * * *", Active: false},
	} {
		row.ProjectID = project.ID

		if _, err := s.Schedules.Create(ctx, project, row); err != nil {
			return err
		}
	}

	runner := &model.Runner{
		ProjectID: project.ID,
		Name:      project.Name + " Runner",
		Token:     secret.Generate(32),
	}

	if project.Slug == "demo" {
		runner.Token = DemoRunnerToken
	}

	if err := runner.SerializeSecret(s.encrypt.Passphrase); err != nil {
		return err
	}

	runner, err = s.Runners.Create(ctx, project, runner)

	if err != nil {
		return err
	}

	for _, row := range demoRuns {
		template, err := s.Templates.Show(ctx, project, row.template)

		if err != nil {
			return err
		}

		if err := s.demoExecution(ctx, project, template, runner, row); err != nil {
			return err
		}
	}

	return nil
}

func (s *Store) demoExecution(ctx context.Context, project *model.Project, template *model.Template, runner *model.Runner, row demoRun) error {
	record := &model.Execution{
		ProjectID:  project.ID,
		TemplateID: template.ID,
		Path:       template.Path,
		Limit:      row.limit,
		Branch:     row.branch,
		Debug:      row.debug,
	}

	created, err := s.Executions.Create(ctx, project, record)

	if err != nil {
		return err
	}

	started := time.Now().Add(-row.age)
	update := s.handle.NewUpdate().
		Model((*model.Execution)(nil)).
		Set("status = ?", row.status).
		Set("created_at = ?", started).
		Set("updated_at = ?", started.Add(90*time.Second)).
		Where("id = ?", created.ID)

	if row.status != model.ExecutionStatusWaiting {
		update = update.
			Set("runner_id = ?", runner.ID).
			Set("acked_at = ?", started.Add(2*time.Second))
	}

	if _, err := update.Exec(ctx); err != nil {
		return err
	}

	for _, chunk := range demoOutput(template, row.status) {
		if _, err := s.Executions.CreateOutput(ctx, created.ID, chunk); err != nil {
			return err
		}
	}

	return nil
}

func demoOutput(template *model.Template, status model.ExecutionStatus) []string {
	if status == model.ExecutionStatusWaiting {
		return nil
	}

	chunks := []string{
		fmt.Sprintf("Cloning %s\n", DemoRepository),
		fmt.Sprintf("Starting %s for %s\n", template.Executor, template.Name),
	}

	switch template.Executor {
	case "ansible":
		chunks = append(chunks,
			"\nPLAY [Ping site] ***************************************************\n",
			"\nTASK [Gathering Facts] *********************************************\nok: [localhost]\n",
			"\nTASK [Ping website] ************************************************\n",
		)

		if status == model.ExecutionStatusFailure {
			chunks = append(chunks,
				"fatal: [localhost]: FAILED! => {\"msg\": \"Status code was -1 and not [200]\"}\n",
				"\nPLAY RECAP *********************************************************\nlocalhost : ok=1 changed=0 unreachable=0 failed=1\n",
			)
		} else {
			chunks = append(chunks,
				"ok: [localhost]\n",
				"\nPLAY RECAP *********************************************************\nlocalhost : ok=2 changed=0 unreachable=0 failed=0\n",
			)
		}
	default:
		chunks = append(chunks,
			fmt.Sprintf("\n%s init\nInitializing the backend...\nTerraform has been successfully initialized!\n", template.Executor),
			fmt.Sprintf("\n%s apply\n", template.Executor),
		)

		if status == model.ExecutionStatusFailure {
			chunks = append(chunks, "Error: Invalid provider configuration\n")
		} else {
			chunks = append(chunks, "local_file.example: Creating...\nApply complete! Resources: 1 added, 0 changed, 0 destroyed.\n")
		}
	}

	switch status {
	case model.ExecutionStatusRunning:
		return chunks[:len(chunks)-1]
	case model.ExecutionStatusStopped:
		return append(chunks[:3], "\nExecution stopped by user\n")
	default:
		return chunks
	}
}
