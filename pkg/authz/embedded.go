package authz

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/gexec/gexec/pkg/config"
	openfgav1 "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/openfga/pkg/server"
	serverconfig "github.com/openfga/openfga/pkg/server/config"
	"github.com/openfga/openfga/pkg/storage"
	"github.com/openfga/openfga/pkg/storage/migrate"
	"github.com/openfga/openfga/pkg/storage/mysql"
	"github.com/openfga/openfga/pkg/storage/postgres"
	"github.com/openfga/openfga/pkg/storage/sqlcommon"
	"github.com/openfga/openfga/pkg/storage/sqlite"
)

// embedded implements Checker by calling an in-process OpenFGA server
// directly, with its own isolated datastore. There is no network listener
// involved, the server's methods are simply called in-process.
type embedded struct {
	srv     *server.Server
	ds      storage.OpenFGADatastore
	storeID string
	modelID string
}

func embeddedDSN(cfg config.Authz) (engine, uri string, err error) {
	meta := url.Values{}

	for key, val := range cfg.Options {
		meta.Set(key, val)
	}

	switch cfg.Driver {
	case "", "sqlite", "sqlite3":
		engine = "sqlite"
		uri = cfg.Name

		if len(meta) > 0 {
			uri = fmt.Sprintf("%s?%s", cfg.Name, meta.Encode())
		}
	case "mysql", "mariadb":
		engine = "mysql"

		host := cfg.Address
		port := cfg.Port

		if port == "" {
			port = "3306"
		}

		userinfo := cfg.Username

		if cfg.Password != "" {
			userinfo = fmt.Sprintf("%s:%s", cfg.Username, cfg.Password)
		}

		uri = fmt.Sprintf("%s@tcp(%s:%s)/%s", userinfo, host, port, cfg.Name)

		if len(meta) > 0 {
			uri = fmt.Sprintf("%s?%s", uri, meta.Encode())
		}
	case "postgres", "postgresql":
		engine = "postgres"

		host := cfg.Address
		port := cfg.Port

		if port == "" {
			port = "5432"
		}

		u := &url.URL{
			Scheme: "postgres",
			Host:   fmt.Sprintf("%s:%s", host, port),
			Path:   "/" + cfg.Name,
		}

		if cfg.Username != "" {
			if cfg.Password != "" {
				u.User = url.UserPassword(cfg.Username, cfg.Password)
			} else {
				u.User = url.User(cfg.Username)
			}
		}

		if _, ok := meta["sslmode"]; !ok {
			meta.Set("sslmode", "disable")
		}

		u.RawQuery = meta.Encode()
		uri = u.String()
	default:
		return "", "", fmt.Errorf("unknown authz driver: %s", cfg.Driver)
	}

	return engine, uri, nil
}

func newEmbedded(cfg config.Authz) (Checker, error) {
	engine, uri, err := embeddedDSN(cfg)

	if err != nil {
		return nil, err
	}

	release, err := lockMigration(context.Background(), engine, uri)

	if err != nil {
		return nil, err
	}

	err = migrate.RunMigrations(migrate.MigrationConfig{
		Engine:      engine,
		URI:         uri,
		Timeout:     30 * time.Second,
		PingTimeout: 5 * time.Second,
	})

	release()

	if err != nil {
		return nil, fmt.Errorf("failed to migrate authz datastore: %w", err)
	}

	dsCfg := &sqlcommon.Config{
		MaxTuplesPerWriteField: serverconfig.DefaultMaxTuplesPerWrite,
		MaxTypesPerModelField:  serverconfig.DefaultMaxTypesPerAuthorizationModel,
	}

	var ds storage.OpenFGADatastore

	switch engine {
	case "sqlite":
		ds, err = sqlite.New(uri, dsCfg)
	case "mysql":
		ds, err = mysql.New(uri, dsCfg)
	case "postgres":
		ds, err = postgres.New(uri, dsCfg)
	default:
		err = fmt.Errorf("unknown authz driver: %s", cfg.Driver)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to open authz datastore: %w", err)
	}

	srv, err := server.NewServerWithOpts(
		server.WithDatastore(ds),
		server.WithMaxAuthorizationModelSizeInBytes(serverconfig.DefaultMaxAuthorizationModelSizeInBytes),
		server.WithResolveNodeLimit(serverconfig.DefaultResolveNodeLimit),
		server.WithResolveNodeBreadthLimit(serverconfig.DefaultResolveNodeBreadthLimit),
	)

	if err != nil {
		ds.Close()

		return nil, fmt.Errorf("failed to start embedded authz server: %w", err)
	}

	ctx := context.Background()

	storeID, err := ensureEmbeddedStore(ctx, srv)

	if err != nil {
		srv.Close()

		return nil, err
	}

	modelID, err := ensureEmbeddedModel(ctx, srv, storeID)

	if err != nil {
		srv.Close()

		return nil, err
	}

	return &embedded{
		srv:     srv,
		ds:      ds,
		storeID: storeID,
		modelID: modelID,
	}, nil
}

func ensureEmbeddedStore(ctx context.Context, srv *server.Server) (string, error) {
	stores, err := srv.ListStores(ctx, &openfgav1.ListStoresRequest{})

	if err != nil {
		return "", fmt.Errorf("failed to list authz stores: %w", err)
	}

	for _, store := range stores.GetStores() {
		if store.GetName() == storeName {
			return store.GetId(), nil
		}
	}

	created, err := srv.CreateStore(ctx, &openfgav1.CreateStoreRequest{Name: storeName})

	if err != nil {
		return "", fmt.Errorf("failed to create authz store: %w", err)
	}

	return created.GetId(), nil
}

func ensureEmbeddedModel(ctx context.Context, srv *server.Server, storeID string) (string, error) {
	model, err := compiledModel()

	if err != nil {
		return "", err
	}

	digest, err := modelDigest(model.GetSchemaVersion(), model.GetTypeDefinitions(), model.GetConditions())

	if err != nil {
		return "", err
	}

	existing, err := srv.ReadAuthorizationModels(ctx, &openfgav1.ReadAuthorizationModelsRequest{StoreId: storeID})

	if err != nil {
		return "", fmt.Errorf("failed to read authz models: %w", err)
	}

	for _, candidate := range existing.GetAuthorizationModels() {
		candidateDigest, err := modelDigest(candidate.GetSchemaVersion(), candidate.GetTypeDefinitions(), candidate.GetConditions())

		if err != nil {
			return "", err
		}

		if candidateDigest == digest {
			return candidate.GetId(), nil
		}
	}

	written, err := srv.WriteAuthorizationModel(ctx, &openfgav1.WriteAuthorizationModelRequest{
		StoreId:         storeID,
		SchemaVersion:   model.GetSchemaVersion(),
		TypeDefinitions: model.GetTypeDefinitions(),
		Conditions:      model.GetConditions(),
	})

	if err != nil {
		return "", fmt.Errorf("failed to write authz model: %w", err)
	}

	return written.GetAuthorizationModelId(), nil
}

func (e *embedded) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	resp, err := e.srv.Check(ctx, &openfgav1.CheckRequest{
		StoreId:              e.storeID,
		AuthorizationModelId: e.modelID,
		TupleKey: &openfgav1.CheckRequestTupleKey{
			User:     subject,
			Relation: relation,
			Object:   object,
		},
	})

	if err != nil {
		return false, fmt.Errorf("failed to check authorization: %w", err)
	}

	return resp.GetAllowed(), nil
}

func (e *embedded) Write(ctx context.Context, tuples ...TupleKey) error {
	if len(tuples) == 0 {
		return nil
	}

	keys := make([]*openfgav1.TupleKey, 0, len(tuples))

	for _, tuple := range tuples {
		keys = append(keys, &openfgav1.TupleKey{
			User:     tuple.Subject,
			Relation: tuple.Relation,
			Object:   tuple.Object,
		})
	}

	_, err := e.srv.Write(ctx, &openfgav1.WriteRequest{
		StoreId:              e.storeID,
		AuthorizationModelId: e.modelID,
		Writes: &openfgav1.WriteRequestWrites{
			TupleKeys:   keys,
			OnDuplicate: "ignore",
		},
	})

	if err != nil {
		return fmt.Errorf("failed to write authz tuples: %w", err)
	}

	return nil
}

func (e *embedded) Delete(ctx context.Context, tuples ...TupleKey) error {
	if len(tuples) == 0 {
		return nil
	}

	keys := make([]*openfgav1.TupleKeyWithoutCondition, 0, len(tuples))

	for _, tuple := range tuples {
		keys = append(keys, &openfgav1.TupleKeyWithoutCondition{
			User:     tuple.Subject,
			Relation: tuple.Relation,
			Object:   tuple.Object,
		})
	}

	_, err := e.srv.Write(ctx, &openfgav1.WriteRequest{
		StoreId:              e.storeID,
		AuthorizationModelId: e.modelID,
		Deletes: &openfgav1.WriteRequestDeletes{
			TupleKeys: keys,
			OnMissing: "ignore",
		},
	})

	if err != nil {
		return fmt.Errorf("failed to delete authz tuples: %w", err)
	}

	return nil
}

func (e *embedded) Read(ctx context.Context, object string, relations ...string) ([]TupleKey, error) {
	return e.read(ctx, &openfgav1.ReadRequestTupleKey{Object: object}, relations...)
}

func (e *embedded) ListObjects(ctx context.Context, subject, relation, objectType string) ([]string, error) {
	resp, err := e.srv.ListObjects(ctx, &openfgav1.ListObjectsRequest{
		StoreId:              e.storeID,
		AuthorizationModelId: e.modelID,
		Type:                 objectType,
		Relation:             relation,
		User:                 subject,
	})

	if err != nil {
		return nil, fmt.Errorf("failed to list authz objects: %w", err)
	}

	return resp.GetObjects(), nil
}

func (e *embedded) ReadByUser(ctx context.Context, subject, objectType string, relations ...string) ([]TupleKey, error) {
	return e.read(ctx, &openfgav1.ReadRequestTupleKey{Object: objectType + ":", User: subject}, relations...)
}

func (e *embedded) ReadAll(ctx context.Context) ([]TupleKey, error) {
	return e.read(ctx, nil)
}

// read pages through every tuple matching tupleKey, keeping only the given
// relations when any are provided.
func (e *embedded) read(ctx context.Context, tupleKey *openfgav1.ReadRequestTupleKey, relations ...string) ([]TupleKey, error) {
	wanted := make(map[string]bool, len(relations))

	for _, r := range relations {
		wanted[r] = true
	}

	results := make([]TupleKey, 0)

	var token string

	for {
		resp, err := e.srv.Read(ctx, &openfgav1.ReadRequest{
			StoreId:           e.storeID,
			TupleKey:          tupleKey,
			ContinuationToken: token,
		})

		if err != nil {
			return nil, fmt.Errorf("failed to read authz tuples: %w", err)
		}

		for _, tuple := range resp.GetTuples() {
			if len(wanted) > 0 && !wanted[tuple.GetKey().GetRelation()] {
				continue
			}

			results = append(results, toTupleKey(tuple))
		}

		token = resp.GetContinuationToken()

		if token == "" {
			return results, nil
		}
	}
}

func (e *embedded) Ready(ctx context.Context) error {
	ready, err := e.srv.IsReady(ctx)

	if err != nil {
		return fmt.Errorf("failed to check authz readiness: %w", err)
	}

	if !ready {
		return fmt.Errorf("authz server is not ready")
	}

	return nil
}

func (e *embedded) Close() error {
	e.srv.Close()
	e.ds.Close()

	return nil
}

func toTupleKey(tuple *openfgav1.Tuple) TupleKey {
	key := tuple.GetKey()
	result := TupleKey{
		Object:   key.GetObject(),
		Relation: key.GetRelation(),
		Subject:  key.GetUser(),
	}

	if ts := tuple.GetTimestamp(); ts != nil {
		result.CreatedAt = ts.AsTime()
	}

	return result
}
