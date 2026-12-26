package model

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

func TestNewID(t *testing.T) {
	id := NewID()

	require.Len(t, id, 26)

	parsed, err := ulid.ParseStrict(id)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now(), ulid.Time(parsed.Time()), 5*time.Second)
}

func TestNewIDIsUniqueAndSortableByCreation(t *testing.T) {
	const count = 5000

	seen := make(map[string]struct{}, count)
	previous := ""

	for range count {
		id := NewID()

		require.NotContains(t, seen, id)
		require.Greater(t, id, previous, "ids created later sort after earlier ones")

		seen[id] = struct{}{}
		previous = id
	}
}

// records lists every model that creates its own identifier on insert.
func records() []bun.BeforeAppendModelHook {
	return []bun.BeforeAppendModelHook{
		&Credential{}, &Environment{}, &EnvironmentSecret{}, &EnvironmentValue{},
		&Event{}, &Execution{}, &Group{}, &Inventory{}, &Output{}, &Project{},
		&Repository{}, &Runner{}, &Schedule{}, &Template{}, &TemplateSurvey{},
		&TemplateValue{}, &TemplateVault{}, &User{}, &UserAuth{}, &UserToken{},
	}
}

func TestModelsGenerateULIDsOnInsert(t *testing.T) {
	for _, record := range records() {
		name := reflect.TypeOf(record).Elem().Name()

		require.NoError(t, record.BeforeAppendModel(context.Background(), &bun.InsertQuery{}), name)

		id := reflect.ValueOf(record).Elem().FieldByName("ID").String()

		_, err := ulid.ParseStrict(id)
		require.NoError(t, err, "%s got id %q", name, id)
	}
}

func TestModelsKeepAnExistingIDOnInsert(t *testing.T) {
	existing := NewID()

	for _, record := range records() {
		name := reflect.TypeOf(record).Elem().Name()

		reflect.ValueOf(record).Elem().FieldByName("ID").SetString(existing)

		require.NoError(t, record.BeforeAppendModel(context.Background(), &bun.InsertQuery{}), name)
		require.Equal(t, existing, reflect.ValueOf(record).Elem().FieldByName("ID").String(), name)
	}
}

func TestIdentifierColumnsFitAULID(t *testing.T) {
	for _, record := range records() {
		typ := reflect.TypeOf(record).Elem()

		for i := range typ.NumField() {
			field := typ.Field(i)

			if field.Type.Kind() != reflect.String || (field.Name != "ID" && !strings.HasSuffix(field.Name, "ID")) {
				continue
			}

			tag := field.Tag.Get("bun")

			if !strings.Contains(tag, "varchar(") {
				continue
			}

			require.Contains(t, tag, "varchar(26)", "%s.%s", typ.Name(), field.Name)
		}
	}
}
