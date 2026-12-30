package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/matt-riley/mjrwtf/internal/adapters/repository"
	"github.com/matt-riley/mjrwtf/internal/application"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/stretchr/testify/require"
)

func TestGeneratedURLRedirect(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	srv, err := New(testConfig(), db, testLogger())
	require.NoError(t, err)
	defer func() { _ = srv.Shutdown(context.Background()) }()
	repo := repository.NewSQLiteURLRepository(db)
	codes := []string{"health", "create", "logout", "abc123"}
	attempts := 0
	gen, err := url.NewGenerator(repo, url.GeneratorConfig{
		CodeLength: 6, MaxRetries: 4,
		Candidate: func() (string, error) {
			attempts++
			return codes[attempts-1], nil
		},
	})
	require.NoError(t, err)
	ctx := context.Background()
	create := application.NewCreateURLUseCase(gen, "https://mjr.wtf")
	result, err := create.Execute(ctx, application.CreateURLRequest{OriginalURL: "https://example.com", CreatedBy: "user"})
	require.NoError(t, err)
	require.Equal(t, 4, attempts)
	require.Equal(t, "https://mjr.wtf/abc123", result.ShortURL)
	count, err := repo.Count(ctx, "user")
	require.NoError(t, err)
	require.Equal(t, 1, count)
	rec := httptest.NewRecorder()
	srv.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, result.ShortURL, nil))
	require.Equal(t, http.StatusFound, rec.Code)
	require.Equal(t, "https://example.com", rec.Header().Get("Location"))
}
