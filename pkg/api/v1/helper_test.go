package v1

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFromPtr(t *testing.T) {
	require.Equal(t, "", FromPtr[string](nil))
	require.Equal(t, 0, FromPtr[int](nil))
	require.Nil(t, FromPtr[[]string](nil))
	require.Equal(t, "value", FromPtr(ToPtr("value")))
	require.Equal(t, 3, FromPtr(ToPtr(3)))
}
