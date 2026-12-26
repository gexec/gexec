package authz

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"sort"

	openfgav1 "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/language/pkg/go/transformer"
	"google.golang.org/protobuf/proto"
)

//go:embed model.fga
var modelDSL string

// storeName is the fixed, deterministic name used to resolve-or-create the
// gexec authorization store, so no store id needs to be pre-configured.
const storeName = "gexec"

// compiledModel compiles the checked-in DSL into its protobuf representation.
func compiledModel() (*openfgav1.AuthorizationModel, error) {
	model, err := transformer.TransformDSLToProto(modelDSL)

	if err != nil {
		return nil, fmt.Errorf("failed to compile authorization model: %w", err)
	}

	return model, nil
}

// modelDigest computes a deterministic digest over a model's schema version,
// type definitions and conditions, so callers can detect whether an already
// stored model matches the desired one without rewriting it on every boot.
func modelDigest(schemaVersion string, typeDefinitions []*openfgav1.TypeDefinition, conditions map[string]*openfgav1.Condition) (string, error) {
	sum := sha256.New()

	sum.Write([]byte(schemaVersion))

	opts := proto.MarshalOptions{Deterministic: true}

	for _, def := range typeDefinitions {
		bytes, err := opts.Marshal(def)

		if err != nil {
			return "", fmt.Errorf("failed to marshal type definition: %w", err)
		}

		sum.Write(bytes)
	}

	names := make([]string, 0, len(conditions))

	for name := range conditions {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		bytes, err := opts.Marshal(conditions[name])

		if err != nil {
			return "", fmt.Errorf("failed to marshal condition: %w", err)
		}

		sum.Write([]byte(name))
		sum.Write(bytes)
	}

	return hex.EncodeToString(sum.Sum(nil)), nil
}
