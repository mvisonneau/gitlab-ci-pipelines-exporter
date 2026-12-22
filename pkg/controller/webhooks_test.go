package controller

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	goGitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/mvisonneau/gitlab-ci-pipelines-exporter/pkg/config"
	"github.com/mvisonneau/gitlab-ci-pipelines-exporter/pkg/schemas"
)

func TestTriggerRefMetricsPull(t *testing.T) {
	ctx, c, _, srv := newTestController(config.Config{})
	srv.Close()

	ref1 := schemas.Ref{
		Project: schemas.NewProject("group/foo"),
		Name:    "main",
	}

	p2 := schemas.NewProject("group/bar")
	ref2 := schemas.Ref{
		Project: p2,
		Name:    "main",
	}

	assert.NoError(t, c.Store.SetRef(ctx, ref1))
	assert.NoError(t, c.Store.SetProject(ctx, p2))

	// TODO: Assert results somehow
	c.triggerRefMetricsPull(ctx, ref1)
	c.triggerRefMetricsPull(ctx, ref2)
}

func TestTriggerEnvironmentMetricsPull(t *testing.T) {
	ctx, c, _, srv := newTestController(config.Config{})
	srv.Close()

	p1 := schemas.NewProject("foo/bar")
	env1 := schemas.Environment{
		ProjectName: p1.Name,
		Name:        "dev",
	}

	env2 := schemas.Environment{
		ProjectName: "foo/baz",
		Name:        "prod",
	}

	assert.NoError(t, c.Store.SetProject(ctx, p1))
	assert.NoError(t, c.Store.SetEnvironment(ctx, env1))
	assert.NoError(t, c.Store.SetEnvironment(ctx, env2))

	// TODO: Assert results somehow
	c.triggerEnvironmentMetricsPull(ctx, env1)
	c.triggerEnvironmentMetricsPull(ctx, env2)
}

func TestProcessJobEvent(t *testing.T) {
	tests := map[string]struct {
		event        goGitlab.JobEvent
		expectedKind schemas.RefKind
		expectedName string
	}{
		"branch": {
			event:        goGitlab.JobEvent{Ref: "main"},
			expectedKind: schemas.RefKindBranch,
			expectedName: "main",
		},
		"branch with a numerical name": {
			event:        goGitlab.JobEvent{Ref: "42"},
			expectedKind: schemas.RefKindBranch,
			expectedName: "42",
		},
		"tag": {
			event:        goGitlab.JobEvent{Ref: "v1.0.0", Tag: true},
			expectedKind: schemas.RefKindTag,
			expectedName: "v1.0.0",
		},
		"merge request": {
			event:        goGitlab.JobEvent{Ref: "refs/merge-requests/42/head"},
			expectedKind: schemas.RefKindMergeRequest,
			expectedName: "42",
		},
		"merge request with merged results": {
			event:        goGitlab.JobEvent{Ref: "refs/merge-requests/42/merge"},
			expectedKind: schemas.RefKindMergeRequest,
			expectedName: "42",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, c, mux, srv := newTestController(config.Config{})
			defer srv.Close()

			mux.HandleFunc("/api/v4/projects/1",
				func(w http.ResponseWriter, _ *http.Request) {
					_, _ = fmt.Fprint(w, `{"id":1,"path_with_namespace":"group/foo"}`)
				})

			p := schemas.NewProject("group/foo")
			p.Pull.Refs.Branches.Regexp = ".*"
			p.Pull.Refs.MergeRequests.Enabled = true
			assert.NoError(t, c.Store.SetProject(ctx, p))

			tc.event.ProjectID = 1
			c.processJobEvent(ctx, tc.event)

			refs, err := c.Store.Refs(ctx)
			assert.NoError(t, err)
			assert.Len(t, refs, 1)
			assert.Contains(t, refs, schemas.NewRef(p, tc.expectedKind, tc.expectedName).Key())
		})
	}
}
