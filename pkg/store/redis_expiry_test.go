package store

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/mvisonneau/gitlab-ci-pipelines-exporter/pkg/schemas"
)

func TestRedisExpiryMarkers(t *testing.T) {
	ctx := t.Context()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	p := schemas.NewProject("sample/app")
	ref := schemas.NewRef(p, schemas.RefKindBranch, "main")
	m := schemas.Metric{Kind: schemas.MetricKindStatus, Labels: ref.DefaultLabelsValues(), Value: 1}
	m.Labels["status"] = "running"
	s := NewRedisStore(client, WithTTLConfig(&RedisTTLConfig{
		Project: 3 * time.Hour, Ref: 2 * time.Hour, Metric: time.Hour,
	}))
	require.NoError(t, s.SetProject(ctx, p))
	require.NoError(t, s.SetRef(ctx, ref))
	require.NoError(t, s.SetMetric(ctx, m))
	check := func(project, branch, metric bool) {
		t.Helper()
		require.Equal(t, []bool{project, branch, metric}, []bool{
			s.HasProjectExpired(ctx, p.Key()),
			s.HasRefExpired(ctx, ref.Key()),
			s.HasMetricExpired(ctx, m.Key()),
		})
	}
	check(false, false, false)
	mr.FastForward(time.Hour)
	check(false, false, true)
	mr.FastForward(time.Hour)
	check(false, true, true)
	mr.FastForward(time.Hour)
	check(true, true, true)

	// Missing markers are not evidence of expiry without TTL tracking.
	s = NewRedisStore(client)
	check(false, false, false)

	// A Redis outage must not cause GC to delete everything.
	s = NewRedisStore(client, WithTTLConfig(&RedisTTLConfig{Project: time.Hour, Ref: time.Hour, Metric: time.Hour}))
	require.NoError(t, client.Close())
	check(false, false, false)
}
