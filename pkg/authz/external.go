package authz

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/gexec/gexec/pkg/config"
	fgaSdk "github.com/openfga/go-sdk"
	"github.com/openfga/go-sdk/client"
	"github.com/openfga/go-sdk/credentials"
	"github.com/openfga/language/pkg/go/transformer"
)

// external implements Checker by talking to a standalone OpenFGA server
// over the official SDK.
type external struct {
	client  *client.OpenFgaClient
	modelID string
}

func newExternal(cfg config.Authz) (Checker, error) {
	creds := &credentials.Credentials{
		Method: credentials.CredentialsMethodNone,
	}

	if cfg.Token != "" {
		creds = &credentials.Credentials{
			Method: credentials.CredentialsMethodApiToken,
			Config: &credentials.Config{
				ApiToken: cfg.Token,
			},
		}
	}

	sdk, err := client.NewSdkClient(&client.ClientConfiguration{
		ApiUrl:      cfg.API,
		StoreId:     cfg.Store,
		Credentials: creds,
	})

	if err != nil {
		return nil, fmt.Errorf("failed to create authz client: %w", err)
	}

	ctx := context.Background()

	storeID, err := ensureExternalStore(ctx, sdk, cfg.Store)

	if err != nil {
		return nil, err
	}

	if err := sdk.SetStoreId(storeID); err != nil {
		return nil, fmt.Errorf("failed to set authz store id: %w", err)
	}

	modelID, err := ensureExternalModel(ctx, sdk)

	if err != nil {
		return nil, err
	}

	if err := sdk.SetAuthorizationModelId(modelID); err != nil {
		return nil, fmt.Errorf("failed to set authz model id: %w", err)
	}

	return &external{
		client:  sdk,
		modelID: modelID,
	}, nil
}

func ensureExternalStore(ctx context.Context, sdk *client.OpenFgaClient, storeID string) (string, error) {
	if storeID != "" {
		return storeID, nil
	}

	stores, err := sdk.ListStores(ctx).Execute()

	if err != nil {
		return "", fmt.Errorf("failed to list authz stores: %w", err)
	}

	for _, store := range stores.GetStores() {
		if store.GetName() == storeName {
			return store.GetId(), nil
		}
	}

	created, err := sdk.CreateStore(ctx).Body(client.ClientCreateStoreRequest{Name: storeName}).Execute()

	if err != nil {
		return "", fmt.Errorf("failed to create authz store: %w", err)
	}

	return created.GetId(), nil
}

func ensureExternalModel(ctx context.Context, sdk *client.OpenFgaClient) (string, error) {
	dsl, err := modelJSON()

	if err != nil {
		return "", err
	}

	digest, err := externalDigest(dsl.GetSchemaVersion(), dsl.GetTypeDefinitions(), dsl.GetConditions())

	if err != nil {
		return "", err
	}

	existing, err := sdk.ReadAuthorizationModels(ctx).Execute()

	if err != nil {
		return "", fmt.Errorf("failed to read authz models: %w", err)
	}

	for _, candidate := range existing.GetAuthorizationModels() {
		candidateDigest, err := externalDigest(candidate.GetSchemaVersion(), candidate.GetTypeDefinitions(), candidate.GetConditions())

		if err != nil {
			return "", err
		}

		if candidateDigest == digest {
			return candidate.GetId(), nil
		}
	}

	written, err := sdk.WriteAuthorizationModel(ctx).Body(*dsl).Execute()

	if err != nil {
		return "", fmt.Errorf("failed to write authz model: %w", err)
	}

	return written.GetAuthorizationModelId(), nil
}

// modelJSON compiles the DSL into the SDK's own JSON-tagged request body,
// used instead of the raw protobuf type since the SDK talks REST/JSON.
func modelJSON() (*client.ClientWriteAuthorizationModelRequest, error) {
	raw, err := transformer.TransformDSLToJSON(modelDSL)

	if err != nil {
		return nil, fmt.Errorf("failed to compile authorization model: %w", err)
	}

	body := &client.ClientWriteAuthorizationModelRequest{}

	if err := json.Unmarshal([]byte(raw), body); err != nil {
		return nil, fmt.Errorf("failed to decode authz model: %w", err)
	}

	return body, nil
}

// externalDigest mirrors modelDigest but operates on the SDK's own JSON
// model types instead of protobuf messages, since external mode never
// touches the protobuf types at all.
func externalDigest(schemaVersion string, typeDefinitions []fgaSdk.TypeDefinition, conditions map[string]fgaSdk.Condition) (string, error) {
	bytes, err := json.Marshal(struct {
		SchemaVersion   string                      `json:"schema_version"`
		TypeDefinitions []fgaSdk.TypeDefinition     `json:"type_definitions"`
		Conditions      map[string]fgaSdk.Condition `json:"conditions,omitempty"`
	}{
		SchemaVersion:   schemaVersion,
		TypeDefinitions: typeDefinitions,
		Conditions:      conditions,
	})

	if err != nil {
		return "", fmt.Errorf("failed to marshal authz model: %w", err)
	}

	sum := sha256.Sum256(bytes)

	return hex.EncodeToString(sum[:]), nil
}

func (e *external) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	resp, err := e.client.Check(ctx).Body(client.ClientCheckRequest{
		User:     subject,
		Relation: relation,
		Object:   object,
	}).Execute()

	if err != nil {
		return false, fmt.Errorf("failed to check authorization: %w", err)
	}

	return resp.GetAllowed(), nil
}

func (e *external) Write(ctx context.Context, tuples ...TupleKey) error {
	if len(tuples) == 0 {
		return nil
	}

	writes := make([]client.ClientTupleKey, 0, len(tuples))

	for _, tuple := range tuples {
		writes = append(writes, client.ClientTupleKey{
			User:     tuple.Subject,
			Relation: tuple.Relation,
			Object:   tuple.Object,
		})
	}

	onDuplicate := client.ClientWriteRequestOnDuplicateWrites("ignore")

	_, err := e.client.Write(ctx).Body(client.ClientWriteRequest{
		Writes: writes,
	}).Options(client.ClientWriteOptions{
		Conflict: client.ClientWriteConflictOptions{
			OnDuplicateWrites: onDuplicate,
		},
	}).Execute()

	if err != nil {
		return fmt.Errorf("failed to write authz tuples: %w", err)
	}

	return nil
}

func (e *external) Delete(ctx context.Context, tuples ...TupleKey) error {
	if len(tuples) == 0 {
		return nil
	}

	deletes := make([]client.ClientTupleKeyWithoutCondition, 0, len(tuples))

	for _, tuple := range tuples {
		deletes = append(deletes, client.ClientTupleKeyWithoutCondition{
			User:     tuple.Subject,
			Relation: tuple.Relation,
			Object:   tuple.Object,
		})
	}

	onMissing := client.ClientWriteRequestOnMissingDeletes("ignore")

	_, err := e.client.Write(ctx).Body(client.ClientWriteRequest{
		Deletes: deletes,
	}).Options(client.ClientWriteOptions{
		Conflict: client.ClientWriteConflictOptions{
			OnMissingDeletes: onMissing,
		},
	}).Execute()

	if err != nil {
		return fmt.Errorf("failed to delete authz tuples: %w", err)
	}

	return nil
}

func (e *external) Read(ctx context.Context, object string, relations ...string) ([]TupleKey, error) {
	return e.read(ctx, client.ClientReadRequest{Object: &object}, relations...)
}

func (e *external) ListObjects(ctx context.Context, subject, relation, objectType string) ([]string, error) {
	resp, err := e.client.ListObjects(ctx).Body(client.ClientListObjectsRequest{
		User:     subject,
		Relation: relation,
		Type:     objectType,
	}).Execute()

	if err != nil {
		return nil, fmt.Errorf("failed to list authz objects: %w", err)
	}

	return resp.GetObjects(), nil
}

func (e *external) ReadByUser(ctx context.Context, subject, objectType string, relations ...string) ([]TupleKey, error) {
	typeOnly := objectType + ":"

	return e.read(ctx, client.ClientReadRequest{Object: &typeOnly, User: &subject}, relations...)
}

func (e *external) ReadAll(ctx context.Context) ([]TupleKey, error) {
	return e.read(ctx, client.ClientReadRequest{})
}

// read pages through every tuple matching body, keeping only the given
// relations when any are provided.
func (e *external) read(ctx context.Context, body client.ClientReadRequest, relations ...string) ([]TupleKey, error) {
	wanted := make(map[string]bool, len(relations))

	for _, r := range relations {
		wanted[r] = true
	}

	results := make([]TupleKey, 0)

	var token string

	for {
		opts := client.ClientReadOptions{}

		if token != "" {
			opts.ContinuationToken = &token
		}

		resp, err := e.client.Read(ctx).Body(body).Options(opts).Execute()

		if err != nil {
			return nil, fmt.Errorf("failed to read authz tuples: %w", err)
		}

		for _, tuple := range resp.GetTuples() {
			if len(wanted) > 0 && !wanted[tuple.Key.Relation] {
				continue
			}

			results = append(results, toExternalTupleKey(tuple))
		}

		token = resp.GetContinuationToken()

		if token == "" {
			return results, nil
		}
	}
}

func (e *external) Ready(ctx context.Context) error {
	if _, err := e.client.ListStores(ctx).Execute(); err != nil {
		return fmt.Errorf("authz server is not ready: %w", err)
	}

	return nil
}

func (e *external) Close() error {
	return nil
}

func toExternalTupleKey(tuple fgaSdk.Tuple) TupleKey {
	key := tuple.GetKey()
	result := TupleKey{
		Object:   key.GetObject(),
		Relation: key.GetRelation(),
		Subject:  key.GetUser(),
	}

	if ts, ok := tuple.GetTimestampOk(); ok && ts != nil {
		result.CreatedAt = *ts
	}

	return result
}
