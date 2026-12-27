package main

// packagingProfiles are the files of packaging/config: the server and the
// runner file of the packages, generated from the same tree as
// config/config.yml with the paths and ports of an installed package.
func packagingProfiles() map[string]profile {
	return map[string]profile{
		"server.yaml": {
			sections: []string{
				"server", "metrics", "tracing", "log", "database", "auth", "authz", "queue", "upload",
				"ratelimit", "scim", "encrypt", "admin", "i18n", "scheduler", "state",
			},
			values: map[string]any{
				"database.name":       "/var/lib/gexec/gexec.sqlite3",
				"authz.driver":        "sqlite3",
				"authz.name":          "/var/lib/gexec/authz.sqlite3",
				"queue.embedded.path": "/var/lib/gexec/queue",
				"upload.path":         "/var/lib/gexec/uploads/",
			},
		},
		"runner.yaml": {
			sections: []string{"metrics", "tracing", "log", "runner", "sandbox"},
			values: map[string]any{
				"metrics.addr": "0.0.0.0:8001",
			},
		},
	}
}
