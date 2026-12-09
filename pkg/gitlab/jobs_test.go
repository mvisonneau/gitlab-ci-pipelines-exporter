package gitlab

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/mvisonneau/gitlab-ci-pipelines-exporter/pkg/schemas"
)

func TestListRefPipelineJobs(t *testing.T) {
	ctx, mux, server, c := getMockedClient()
	defer server.Close()

	ref := schemas.Ref{
		Project: schemas.NewProject("foo"),
		Name:    "yay",
	}

	// Test with no most recent pipeline defined
	jobs, err := c.ListRefPipelineJobs(ctx, ref)
	assert.NoError(t, err)
	assert.Len(t, jobs, 0)

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/jobs",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `[{"id":10}]`)
		})

	mux.HandleFunc("/api/v4/projects/11/pipelines/2/jobs",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `[{"id":20}]`)
		})

	mux.HandleFunc("/api/v4/projects/12/pipelines/3/jobs",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `[{"id":30}]`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/bridges",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `[{"id":1,"downstream_pipeline":{"id":2, "project_id": 11}}]`)
		})

	mux.HandleFunc("/api/v4/projects/11/pipelines/2/bridges",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `[{"id":1,"downstream_pipeline":{"id":3, "project_id": 12}}]`)
		})

	mux.HandleFunc("/api/v4/projects/12/pipelines/3/bridges",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `[]`)
		})

	ref.LatestPipeline = schemas.Pipeline{
		ID: 1,
	}

	jobs, err = c.ListRefPipelineJobs(ctx, ref)
	assert.NoError(t, err)
	assert.Equal(t, []schemas.Job{
		{ID: 10},
		{ID: 20},
		{ID: 30},
	}, jobs)

	// Test invalid project id
	ref.Project.Name = "bar"
	_, err = c.ListRefPipelineJobs(ctx, ref)
	assert.Error(t, err)
}

func TestListPipelineJobs(t *testing.T) {
	ctx, mux, server, c := getMockedClient()
	defer server.Close()

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/jobs",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			expectedQueryParams := url.Values{
				"page":     []string{"1"},
				"per_page": []string{"100"},
			}
			assert.Equal(t, expectedQueryParams, r.URL.Query())
			_, _ = fmt.Fprint(w, `[{"id":1},{"id":2}]`)
		})

	mux.HandleFunc("/api/v4/projects/bar/pipelines/1/jobs",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})

	jobs, err := c.ListPipelineJobs(ctx, "foo", 1)
	assert.NoError(t, err)
	assert.Len(t, jobs, 2)

	// Test invalid project id
	_, err = c.ListPipelineJobs(ctx, "bar", 1)
	assert.Error(t, err)
}

func TestListPipelineBridges(t *testing.T) {
	ctx, mux, server, c := getMockedClient()
	defer server.Close()

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/bridges",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			expectedQueryParams := url.Values{
				"page":     []string{"1"},
				"per_page": []string{"100"},
			}
			assert.Equal(t, expectedQueryParams, r.URL.Query())
			_, _ = fmt.Fprint(w, `[{"id":1,"pipeline":{"id":100}}]`)
		})

	mux.HandleFunc("/api/v4/projects/bar/pipelines/1/bridges",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})

	bridges, err := c.ListPipelineBridges(ctx, "foo", 1)
	assert.NoError(t, err)
	assert.Len(t, bridges, 1)

	// Test invalid project id
	_, err = c.ListPipelineBridges(ctx, "bar", 1)
	assert.Error(t, err)
}

func TestListRefMostRecentJobs(t *testing.T) {
	tests := []struct {
		name                string
		keysetPagination    bool
		expectedQueryParams url.Values
	}{
		{
			name:             "offset pagination",
			keysetPagination: false,
			expectedQueryParams: url.Values{
				"page":     []string{"1"},
				"per_page": []string{"100"},
			},
		},
		{
			name:             "keyset pagination",
			keysetPagination: true,
			expectedQueryParams: url.Values{
				"pagination": []string{"keyset"},
				"per_page":   []string{"100"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx, mux, server, c := getMockedClient()
			defer server.Close()

			if tc.keysetPagination {
				c.UpdateVersion(NewGitLabVersion("16.0.0"))
			} else {
				c.UpdateVersion(NewGitLabVersion("15.0.0"))
			}

			ref := schemas.Ref{
				Project: schemas.NewProject("foo"),
				Name:    "yay",
			}

			jobs, err := c.ListRefMostRecentJobs(ctx, ref)
			assert.NoError(t, err)
			assert.Len(t, jobs, 0)

			mux.HandleFunc("/api/v4/projects/foo/jobs",
				func(w http.ResponseWriter, r *http.Request) {
					assert.Equal(t, "GET", r.Method)
					assert.Equal(t, tc.expectedQueryParams, r.URL.Query())
					_, _ = fmt.Fprint(w, `[{"id":3,"name":"foo","ref":"yay"},{"id":4,"name":"bar","ref":"yay"}]`)
				})

			mux.HandleFunc("/api/v4/projects/bar/jobs",
				func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusNotFound)
				})

			ref.LatestJobs = schemas.Jobs{
				"foo": {
					ID:   1,
					Name: "foo",
				},
				"bar": {
					ID:   2,
					Name: "bar",
				},
			}

			jobs, err = c.ListRefMostRecentJobs(ctx, ref)
			assert.NoError(t, err)
			assert.Len(t, jobs, 2)
			assert.Equal(t, int64(3), jobs[0].ID)
			assert.Equal(t, int64(4), jobs[1].ID)

			ref.LatestJobs["baz"] = schemas.Job{
				ID:   5,
				Name: "baz",
			}

			jobs, err = c.ListRefMostRecentJobs(ctx, ref)
			assert.NoError(t, err)
			assert.Len(t, jobs, 2)
			assert.Equal(t, int64(3), jobs[0].ID)
			assert.Equal(t, int64(4), jobs[1].ID)

			// Test invalid project id
			ref.Project.Name = "bar"
			_, err = c.ListRefMostRecentJobs(ctx, ref)
			assert.Error(t, err)
		})
	}
}

// TestListRefMostRecentJobsOffsetPagination ensures that the offset pagination fallback, used when
// the GitLab version is unknown, moves on to the next page instead of requesting the first one forever.
func TestListRefMostRecentJobsOffsetPagination(t *testing.T) {
	_, mux, server, c := getMockedClient()
	defer server.Close()

	// Unknown GitLab version (e.g. GitLab was not reachable at startup) -> offset pagination
	c.UpdateVersion(NewGitLabVersion(""))

	var firstPageRequests, secondPageRequests atomic.Int32

	mux.HandleFunc("/api/v4/projects/foo/jobs",
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "1" {
				firstPageRequests.Add(1)
				w.Header().Set("X-Page", "1")
				w.Header().Set("X-Next-Page", "2")
				_, _ = fmt.Fprint(w, `[{"id":10,"name":"foo","ref":"other"}]`)

				return
			}

			secondPageRequests.Add(1)
			w.Header().Set("X-Page", "2")
			_, _ = fmt.Fprint(w, `[{"id":3,"name":"foo","ref":"yay"}]`)
		})

	ref := schemas.Ref{
		Project: schemas.NewProject("foo"),
		Name:    "yay",
		LatestJobs: schemas.Jobs{
			"foo": {
				ID:   1,
				Name: "foo",
			},
		},
	}

	// Without pagination the first page would be requested until the deadline is exceeded
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	jobs, err := c.ListRefMostRecentJobs(ctx, ref)
	assert.NoError(t, err)
	assert.Len(t, jobs, 1)
	assert.Equal(t, int64(3), jobs[0].ID)
	assert.Equal(t, int32(1), firstPageRequests.Load())
	assert.Equal(t, int32(1), secondPageRequests.Load())
}
