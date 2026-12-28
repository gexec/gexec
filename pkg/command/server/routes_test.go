package command

import (
	"bytes"
	"encoding/json"
	"testing"

	v1 "github.com/gexec/gexec/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func contractOperations(t *testing.T) v1.Operations {
	t.Helper()

	spec, err := v1.GetSpec()
	require.NoError(t, err)

	operations, err := v1.LoadOperations(spec)
	require.NoError(t, err)

	return operations
}

func TestPrintRoutesTable(t *testing.T) {
	var out bytes.Buffer

	require.NoError(t, printRoutes(&out, contractOperations(t), "/api/v1", "table"))

	text := out.String()
	require.Contains(t, text, "METHOD")
	require.Contains(t, text, "/api/v1/projects/{project_id}")
	require.Contains(t, text, "ShowProject")
	require.Contains(t, text, "user project:{project_id}")
	require.Contains(t, text, "ShowAuthConfig")
	require.Contains(t, text, "public")
	require.Contains(t, text, "admin platform:gexec")
}

func TestPrintRoutesJSONCoversTheContract(t *testing.T) {
	operations := contractOperations(t)

	var out bytes.Buffer

	require.NoError(t, printRoutes(&out, operations, "/gexec/api/v1", "json"))

	var routes []map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &routes))
	require.Len(t, routes, len(operations))
	require.NotEmpty(t, routes[0]["authentication"])
	require.Contains(t, routes[0]["path"], "/gexec/api/v1/")
}

func TestPrintRoutesRefusesUnknownFormat(t *testing.T) {
	require.Error(t, printRoutes(&bytes.Buffer{}, contractOperations(t), "/api/v1", "yaml"))
}
