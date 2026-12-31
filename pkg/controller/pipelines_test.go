package controller

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/mvisonneau/gitlab-ci-pipelines-exporter/pkg/config"
	"github.com/mvisonneau/gitlab-ci-pipelines-exporter/pkg/schemas"
)

func TestPullRefMetricsSucceed(t *testing.T) {
	ctx, c, mux, srv := newTestController(config.Config{})
	defer srv.Close()

	mux.HandleFunc("/api/v4/projects/foo/pipelines",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "bar", r.URL.Query().Get("ref"))
			_, _ = fmt.Fprint(w, `[{"id":1}]`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `{"id":1,"created_at":"2016-08-11T11:27:00.085Z", "started_at":"2016-08-11T11:28:00.085Z",
			"duration":300,"queued_duration":60,"status":"running","coverage":"30.2","source":"schedule"}`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/variables",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			_, _ = fmt.Fprint(w, `[{"key":"foo","value":"bar"}]`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/test_report",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			_, _ = fmt.Fprint(w, `{"total_time": 5, "total_count": 1, "success_count": 1, "failed_count": 0, "skipped_count": 0, "error_count": 0, "test_suites": [{"name": "Secure", "total_time": 5, "total_count": 1, "success_count": 1, "failed_count": 0, "skipped_count": 0, "error_count": 0, "test_cases": [{"status": "success", "name": "Security Reports can create an auto-remediation MR", "classname": "vulnerability_management_spec", "execution_time": 5, "system_output": null, "stack_trace": null}]}]}`)
		})

	// Metrics pull shall succeed
	p := schemas.NewProject("foo")
	p.Pull.Pipeline.Variables.Enabled = true
	p.Pull.Pipeline.TestReports.Enabled = true
	p.Pull.Pipeline.TestReports.TestCases.Enabled = true

	assert.NoError(t, c.PullRefMetrics(
		ctx,
		schemas.NewRef(
			p,
			schemas.RefKindBranch,
			"bar",
		)))

	// Check if all the metrics exist
	metrics, _ := c.Store.Metrics(ctx)
	labels := map[string]string{
		"kind":      string(schemas.RefKindBranch),
		"project":   "foo",
		"ref":       "bar",
		"topics":    "",
		"variables": "foo:bar",
		"source":    "schedule",
	}

	runCount := schemas.Metric{
		Kind:   schemas.MetricKindRunCount,
		Labels: labels,
		Value:  0,
	}
	assert.Equal(t, runCount, metrics[runCount.Key()])

	coverage := schemas.Metric{
		Kind:   schemas.MetricKindCoverage,
		Labels: labels,
		Value:  30.2,
	}
	assert.Equal(t, coverage, metrics[coverage.Key()])

	runID := schemas.Metric{
		Kind:   schemas.MetricKindID,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, runID, metrics[runID.Key()])

	queued := schemas.Metric{
		Kind:   schemas.MetricKindQueuedDurationSeconds,
		Labels: labels,
		Value:  60,
	}
	assert.Equal(t, queued, metrics[queued.Key()])

	labels["status"] = "running"
	status := schemas.Metric{
		Kind:   schemas.MetricKindStatus,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, status, metrics[status.Key()])
}

func TestPullRefMetricsUpdatingPipeline(t *testing.T) {
	// given
	ctx, c, mux, srv := newTestController(config.Config{})
	defer srv.Close()
	apiPipeline := `{
		"id":1,
		"created_at":"2016-08-11T11:27:00.085Z",
		"started_at":"2016-08-11T11:28:00.085Z",
		"duration":300,
		"queued_duration":60,
		"status":"running",
		"coverage":"30.2",
		"source":"pipeline"
	}`

	mux.HandleFunc("/api/v4/projects/foo/pipelines",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "bar", r.URL.Query().Get("ref"))
			_, _ = fmt.Fprint(w, `[{"id":1}]`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, apiPipeline)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/variables",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			_, _ = fmt.Fprint(w, `[{"key":"foo","value":"bar"}]`)
		})

	p := schemas.NewProject("foo")
	p.Pull.Pipeline.Variables.Enabled = true

	labels := map[string]string{
		"kind":      string(schemas.RefKindBranch),
		"project":   "foo",
		"ref":       "bar",
		"topics":    "",
		"variables": "foo:bar",
		"source":    "pipeline",
	}

	// when
	assert.NoError(t, c.PullRefMetrics(
		ctx,
		schemas.NewRef(
			p,
			schemas.RefKindBranch,
			"bar",
		)))

	metrics, _ := c.Store.Metrics(ctx)

	// then
	runID := schemas.Metric{
		Kind:   schemas.MetricKindID,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, runID, metrics[runID.Key()])

	labels["status"] = "running"
	status := schemas.Metric{
		Kind:   schemas.MetricKindStatus,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, status, metrics[status.Key()])

	// given again
	apiPipeline = `{
		"id":1,
		"created_at":"2016-08-11T11:27:00.085Z",
		"started_at":"2016-08-11T11:28:00.085Z",
		"duration":300,
		"queued_duration":60,
		"status":"failed",
		"coverage":"30.2",
		"source":"pipeline"
	}`

	labels = map[string]string{
		"kind":      string(schemas.RefKindBranch),
		"project":   "foo",
		"ref":       "bar",
		"topics":    "",
		"variables": "foo:bar",
		"source":    "pipeline",
	}

	// when again
	assert.NoError(t, c.PullRefMetrics(
		ctx,
		schemas.NewRef(
			p,
			schemas.RefKindBranch,
			"bar",
		)))

	metrics, _ = c.Store.Metrics(ctx)

	// then again
	runID = schemas.Metric{
		Kind:   schemas.MetricKindID,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, runID, metrics[runID.Key()])

	labels["status"] = "failed"
	status = schemas.Metric{
		Kind:   schemas.MetricKindStatus,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, status, metrics[status.Key()])
}

func TestPullRefTestReportMetrics(t *testing.T) {
	ctx, c, mux, srv := newTestController(config.Config{})
	defer srv.Close()

	mux.HandleFunc("/api/v4/projects/foo/pipelines",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "bar", r.URL.Query().Get("ref"))
			_, _ = fmt.Fprint(w, `[{"id":1}]`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `{"id":1,"created_at":"2016-08-11T11:27:00.085Z", "started_at":"2016-08-11T11:28:00.085Z",
			"duration":300,"queued_duration":60,"status":"success","coverage":"30.2","source":"schedule"}`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/variables",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			_, _ = fmt.Fprint(w, `[{"key":"foo","value":"bar"}]`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/test_report",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			_, _ = fmt.Fprint(w, `{"total_time": 5, "total_count": 1, "success_count": 1, "failed_count": 0, "skipped_count": 0, "error_count": 0, "test_suites": [{"name": "Secure", "total_time": 5, "total_count": 1, "success_count": 1, "failed_count": 0, "skipped_count": 0, "error_count": 0, "test_cases": [{"status": "success", "name": "Security Reports can create an auto-remediation MR", "classname": "vulnerability_management_spec", "execution_time": 5, "system_output": null, "stack_trace": null}]}]}`)
		})

	// Metrics pull shall succeed
	p := schemas.NewProject("foo")
	p.Pull.Pipeline.Variables.Enabled = true
	p.Pull.Pipeline.TestReports.Enabled = true
	p.Pull.Pipeline.TestReports.TestCases.Enabled = true

	assert.NoError(t, c.PullRefMetrics(
		ctx,
		schemas.NewRef(
			p,
			schemas.RefKindBranch,
			"bar",
		)))

	// Check if all the metrics exist
	metrics, _ := c.Store.Metrics(ctx)
	labels := map[string]string{
		"kind":      string(schemas.RefKindBranch),
		"project":   "foo",
		"ref":       "bar",
		"topics":    "",
		"variables": "foo:bar",
		"source":    "schedule",
	}

	trTotalTime := schemas.Metric{
		Kind:   schemas.MetricKindTestReportTotalTime,
		Labels: labels,
		Value:  5,
	}
	assert.Equal(t, trTotalTime, metrics[trTotalTime.Key()])

	trTotalCount := schemas.Metric{
		Kind:   schemas.MetricKindTestReportTotalCount,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, trTotalCount, metrics[trTotalCount.Key()])

	trSuccessCount := schemas.Metric{
		Kind:   schemas.MetricKindTestReportSuccessCount,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, trSuccessCount, metrics[trSuccessCount.Key()])

	trFailedCount := schemas.Metric{
		Kind:   schemas.MetricKindTestReportFailedCount,
		Labels: labels,
		Value:  0,
	}
	assert.Equal(t, trFailedCount, metrics[trFailedCount.Key()])

	trSkippedCount := schemas.Metric{
		Kind:   schemas.MetricKindTestReportSkippedCount,
		Labels: labels,
		Value:  0,
	}
	assert.Equal(t, trSkippedCount, metrics[trSkippedCount.Key()])

	trErrorCount := schemas.Metric{
		Kind:   schemas.MetricKindTestReportErrorCount,
		Labels: labels,
		Value:  0,
	}
	assert.Equal(t, trErrorCount, metrics[trErrorCount.Key()])

	labels["test_suite_name"] = "Secure"

	tsTotalTime := schemas.Metric{
		Kind:   schemas.MetricKindTestSuiteTotalTime,
		Labels: labels,
		Value:  5,
	}
	assert.Equal(t, tsTotalTime, metrics[tsTotalTime.Key()])

	tsTotalCount := schemas.Metric{
		Kind:   schemas.MetricKindTestSuiteTotalCount,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, tsTotalCount, metrics[tsTotalCount.Key()])

	tsSuccessCount := schemas.Metric{
		Kind:   schemas.MetricKindTestSuiteSuccessCount,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, tsSuccessCount, metrics[tsSuccessCount.Key()])

	tsFailedCount := schemas.Metric{
		Kind:   schemas.MetricKindTestSuiteFailedCount,
		Labels: labels,
		Value:  0,
	}
	assert.Equal(t, tsFailedCount, metrics[tsFailedCount.Key()])

	tsSkippedCount := schemas.Metric{
		Kind:   schemas.MetricKindTestSuiteSkippedCount,
		Labels: labels,
		Value:  0,
	}
	assert.Equal(t, tsSkippedCount, metrics[tsSkippedCount.Key()])

	tsErrorCount := schemas.Metric{
		Kind:   schemas.MetricKindTestSuiteErrorCount,
		Labels: labels,
		Value:  0,
	}
	assert.Equal(t, tsErrorCount, metrics[tsErrorCount.Key()])

	labels["test_case_name"] = "Security Reports can create an auto-remediation MR"
	labels["test_case_classname"] = "vulnerability_management_spec"

	tcExecutionTime := schemas.Metric{
		Kind:   schemas.MetricKindTestCaseExecutionTime,
		Labels: labels,
		Value:  5,
	}
	assert.Equal(t, tcExecutionTime, metrics[tcExecutionTime.Key()])

	labels["status"] = "success"
	tcStatus := schemas.Metric{
		Kind:   schemas.MetricKindTestCaseStatus,
		Labels: labels,
		Value:  1,
	}
	assert.Equal(t, tcStatus, metrics[tcStatus.Key()])
}

func TestPullRefMetricsMergeRequestPipeline(t *testing.T) {
	ctx, c, mux, srv := newTestController(config.Config{})
	defer srv.Close()

	mux.HandleFunc("/api/v4/projects/foo/pipelines",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "refs/merge-requests/1234/head", r.URL.Query().Get("ref"))
			_, _ = fmt.Fprint(w, `[{"id":1}]`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `{"id":1,"updated_at":"2016-08-11T11:28:34.085Z","duration":300,"status":"running","coverage":"30.2","source":"schedule"}`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/variables",
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET", r.Method)
			_, _ = fmt.Fprint(w, `[{"key":"foo","value":"bar"}]`)
		})

	// Metrics pull shall succeed
	p := schemas.NewProject("foo")
	p.Pull.Pipeline.Variables.Enabled = true

	assert.NoError(t, c.PullRefMetrics(
		ctx,
		schemas.NewRef(
			p,
			schemas.RefKindMergeRequest,
			"1234",
		)))
}

func TestPullRefMetricsRefreshesOrphanedJobAfterNewerPipeline(t *testing.T) {
	ctx, c, mux, srv := newTestController(config.Config{})
	defer srv.Close()

	currentPipelines := `[{"id":1}]`
	jobStatus := "running"

	mux.HandleFunc("/api/v4/projects/foo/pipelines",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, currentPipelines)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `{"id":1,"created_at":"2016-08-11T11:27:00.085Z","updated_at":"2016-08-11T11:28:00.085Z","duration":10,"status":"running","source":"push"}`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/1/jobs",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprintf(w, `[{"id":10,"name":"build","stage":"test","ref":"bar","status":%q,"created_at":"2016-08-11T11:28:00.085Z"}]`, jobStatus)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/2",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `{"id":2,"created_at":"2016-08-11T11:30:00.085Z","updated_at":"2016-08-11T11:30:00.085Z","duration":0,"status":"skipped","source":"push"}`)
		})

	mux.HandleFunc("/api/v4/projects/foo/pipelines/2/jobs",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, `[]`)
		})

	mux.HandleFunc("/api/v4/projects/foo/jobs",
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprintf(w, `[{"id":10,"name":"build","stage":"test","ref":"bar","status":%q,"created_at":"2016-08-11T11:28:00.085Z"}]`, jobStatus)
		})

	p := schemas.NewProject("foo")
	p.Pull.Pipeline.Jobs.Enabled = true
	p.Pull.Pipeline.Jobs.FromChildPipelines.Enabled = false
	ref := schemas.NewRef(p, schemas.RefKindBranch, "bar")

	// Poll 1: pipeline 1 is running with job "build" in status "running".
	assert.NoError(t, c.PullRefMetrics(ctx, ref))

	// Job "build" finishes, and a newer skipped pipeline 2 (without "build") becomes latest.
	jobStatus = "success"
	currentPipelines = `[{"id":2}]`

	// Poll 2: observes pipeline 2; Poll 3: pipeline 2 is cached/unchanged and refreshes tracked jobs.
	assert.NoError(t, c.PullRefMetrics(ctx, ref))
	assert.NoError(t, c.PullRefMetrics(ctx, ref))

	metrics, _ := c.Store.Metrics(ctx)
	runningMetric := schemas.Metric{
		Kind: schemas.MetricKindJobStatus,
		Labels: map[string]string{
			"kind":               string(schemas.RefKindBranch),
			"project":            "foo",
			"ref":                "bar",
			"topics":             "",
			"variables":          "",
			"source":             "push",
			"stage":              "test",
			"job_name":           "build",
			"tag_list":           "",
			"failure_reason":     "",
			"runner_description": "",
			"status":             "running",
		},
	}
	successMetric := schemas.Metric{
		Kind: schemas.MetricKindJobStatus,
		Labels: map[string]string{
			"kind":               string(schemas.RefKindBranch),
			"project":            "foo",
			"ref":                "bar",
			"topics":             "",
			"variables":          "",
			"source":             "push",
			"stage":              "test",
			"job_name":           "build",
			"tag_list":           "",
			"failure_reason":     "",
			"runner_description": "",
			"status":             "success",
		},
	}

	assert.Equal(t, float64(0), metrics[runningMetric.Key()].Value)
	assert.Equal(t, float64(1), metrics[successMetric.Key()].Value)
}
