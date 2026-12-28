package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gexec/gexec/pkg/queue"
	"github.com/stretchr/testify/require"
)

type fakeDead struct {
	letters []queue.DeadLetter
	err     error
	retried []uint64
	dropped []uint64
}

func (f *fakeDead) DeadLetters(_ context.Context, limit int, cursor uint64) ([]queue.DeadLetter, uint64, error) {
	if f.err != nil {
		return nil, 0, f.err
	}

	result := []queue.DeadLetter{}

	for _, letter := range f.letters {
		if letter.Sequence > cursor && len(result) < limit {
			result = append(result, letter)
		}
	}

	if len(result) > 0 && result[len(result)-1].Sequence < f.letters[len(f.letters)-1].Sequence {
		return result, result[len(result)-1].Sequence, nil
	}

	return result, 0, nil
}

func (f *fakeDead) find(sequence uint64) error {
	for _, letter := range f.letters {
		if letter.Sequence == sequence {
			return f.err
		}
	}

	return queue.ErrDeadLetterNotFound
}

func (f *fakeDead) RetryDead(_ context.Context, sequence uint64) error {
	if err := f.find(sequence); err != nil {
		return err
	}

	f.retried = append(f.retried, sequence)

	return nil
}

func (f *fakeDead) DiscardDead(_ context.Context, sequence uint64) error {
	if err := f.find(sequence); err != nil {
		return err
	}

	f.dropped = append(f.dropped, sequence)

	return nil
}

func deadFixture() *fakeDead {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	return &fakeDead{letters: []queue.DeadLetter{
		{Sequence: 1, Queue: "cleanup", Error: "old", Attempts: 5, FailedAt: base, TraceID: "abc", Size: 3},
		{Sequence: 2, Queue: "watchdog", Error: "middle", Attempts: 1, FailedAt: base.Add(time.Hour), MessageID: "m"},
		{Sequence: 3, Queue: "cleanup", Error: "new", Attempts: 5, FailedAt: base.Add(2 * time.Hour)},
	}}
}

func TestListDeadLettersSortsAndPages(t *testing.T) {
	api := &API{jobs: deadFixture()}

	desc := ListDeadLettersParamsOrderDesc
	limit := PagingLimitParam(2)
	offset := PagingOffsetParam(1)

	res := httptest.NewRecorder()
	api.ListDeadLetters(res, httptest.NewRequest(http.MethodGet, "/", nil), ListDeadLettersParams{Order: &desc, Limit: &limit, Offset: &offset})

	require.Equal(t, http.StatusOK, res.Code)

	var body DeadLettersResponse
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
	require.EqualValues(t, 3, body.Total)
	require.Len(t, body.DeadLetters, 2)
	require.EqualValues(t, 2, body.DeadLetters[0].Sequence)
	require.EqualValues(t, 1, body.DeadLetters[1].Sequence)
	require.Equal(t, "abc", *body.DeadLetters[1].TraceID)
	require.NotContains(t, res.Body.String(), "payload")
}

func TestListDeadLettersAscendingByDefault(t *testing.T) {
	api := &API{jobs: deadFixture()}

	res := httptest.NewRecorder()
	api.ListDeadLetters(res, httptest.NewRequest(http.MethodGet, "/", nil), ListDeadLettersParams{})

	var body DeadLettersResponse
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
	require.Len(t, body.DeadLetters, 3)
	require.EqualValues(t, 1, body.DeadLetters[0].Sequence)
}

func TestListDeadLettersFailure(t *testing.T) {
	api := &API{jobs: &fakeDead{err: errors.New("down")}}

	res := httptest.NewRecorder()
	api.ListDeadLetters(res, httptest.NewRequest(http.MethodGet, "/", nil), ListDeadLettersParams{})

	require.Equal(t, http.StatusInternalServerError, res.Code)
}

func TestRetryAndDiscardDeadLetter(t *testing.T) {
	fake := deadFixture()
	api := &API{jobs: fake}

	tests := []struct {
		name   string
		call   func(http.ResponseWriter, *http.Request)
		status int
	}{
		{"retry", func(w http.ResponseWriter, r *http.Request) { api.RetryDeadLetter(w, r, 2) }, http.StatusOK},
		{"retry missing", func(w http.ResponseWriter, r *http.Request) { api.RetryDeadLetter(w, r, 9) }, http.StatusNotFound},
		{"discard", func(w http.ResponseWriter, r *http.Request) { api.DiscardDeadLetter(w, r, 3) }, http.StatusOK},
		{"discard missing", func(w http.ResponseWriter, r *http.Request) { api.DiscardDeadLetter(w, r, 9) }, http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := httptest.NewRecorder()
			tt.call(res, httptest.NewRequest(http.MethodPost, "/", nil))

			require.Equal(t, tt.status, res.Code)
		})
	}

	require.Equal(t, []uint64{2}, fake.retried)
	require.Equal(t, []uint64{3}, fake.dropped)

	fake.err = errors.New("down")

	res := httptest.NewRecorder()
	api.RetryDeadLetter(res, httptest.NewRequest(http.MethodPost, "/", nil), 1)
	require.Equal(t, http.StatusInternalServerError, res.Code)
}

func TestDeadLetterEndpointsAreForPlatformAdminsOnly(t *testing.T) {
	spec, err := GetSpec()
	require.NoError(t, err)

	operations, err := LoadOperations(spec)
	require.NoError(t, err)

	for _, id := range []string{"ListDeadLetters", "RetryDeadLetter", "DiscardDeadLetter"} {
		found := false

		for _, op := range operations {
			if op.ID == id {
				found = true

				require.Equal(t, "admin", op.Rule.Relation)
				require.Equal(t, PlatformObject, op.Rule.Object)
			}
		}

		require.True(t, found, id)
	}
}
