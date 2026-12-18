package controller

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/mvisonneau/gitlab-ci-pipelines-exporter/pkg/schemas"
	"github.com/mvisonneau/gitlab-ci-pipelines-exporter/pkg/store"
)

func TestRedisJobExpiry(t *testing.T) {
	for _, sparse := range []bool{true, false} {
		ctx := t.Context()
		mr := miniredis.RunT(t)
		client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = client.Close() })
		s := store.NewRedisStore(client, store.WithTTLConfig(&store.RedisTTLConfig{
			Project: 24 * time.Hour, Ref: 4 * time.Hour, Metric: time.Hour,
		}))
		c := Controller{Redis: client, Store: s}
		p := schemas.NewProject("sample/app")
		p.Pull.Pipeline.Jobs.Enabled = true
		p.OutputSparseStatusMetrics = sparse
		ref := schemas.NewRef(p, schemas.RefKindBranch, "main")
		require.NoError(t, s.SetProject(ctx, p))
		require.NoError(t, s.SetRef(ctx, ref))
		job := schemas.Job{ID: 1, Name: "build", Stage: "build", Status: "running"}
		c.ProcessJobMetrics(ctx, ref, job)
		job.ID, job.Status, job.AllowFailure = 2, "failed", true
		c.ProcessJobMetrics(ctx, ref, job)
		want, err := s.Metrics(ctx)
		require.NoError(t, err)
		require.NotEmpty(t, want)
		for _, m := range want {
			if m.Kind == schemas.MetricKindJobRunCount {
				require.Equal(t, 1.0, m.Value)
			}
		}

		collect := func() schemas.Metrics {
			t.Helper()
			require.NoError(t, c.GarbageCollectMetrics(ctx))
			got, err := s.Metrics(ctx)
			require.NoError(t, err)
			return got
		}
		require.Equal(t, want, collect(), "fresh job must survive GC")
		mr.FastForward(45 * time.Minute)
		c.ProcessJobMetrics(ctx, ref, job)
		mr.FastForward(30 * time.Minute)
		require.Equal(t, want, collect(), "an identical poll must renew the job without counting a retry")
		mr.FastForward(31 * time.Minute)
		require.Empty(t, collect(), "unobserved metrics should expire")
		c.ProcessJobMetrics(ctx, ref, job)
		require.Len(t, collect(), len(want), "the next poll should repopulate missing metrics")
	}
}
