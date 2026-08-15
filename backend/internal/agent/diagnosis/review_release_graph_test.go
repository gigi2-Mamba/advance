package diagnosis

import (
	"context"
	"testing"
	"time"
)

func TestReviewPassedNotOnlineGraphDiagnosesDisabledPublishSwitch(t *testing.T) {
	ctx := context.Background()
	graph, err := NewReviewPassedNotOnlineGraph(ctx, ReviewPassedNotOnlineDeps{
		Review: mockReviewService{
			snapshot: ReviewSnapshot{
				Status:    "passed",
				Opinion:   "审核通过",
				PassedAt:  time.Date(2026, 7, 8, 10, 0, 0, 0, time.UTC),
				Reviewer:  "system",
				RequestID: "review-001",
			},
		},
		Release: mockReleaseService{
			snapshot: ReleaseSnapshot{
				OnlineStatus:    "pending",
				PublishSwitch:   false,
				ReleaseStrategy: "full",
				ConfigVersion:   "release-config-v3",
			},
		},
		Application: mockApplicationService{
			profile: ApplicationProfile{
				AppName:       "Demo App",
				AppStatus:     "active",
				VersionStatus: "approved",
				PackageStatus: "ready",
				Regions:       []string{"CN"},
			},
		},
	})
	if err != nil {
		t.Fatalf("build graph: %v", err)
	}

	report, err := graph.Invoke(ctx, ReviewPassedNotOnlineInput{
		AppID:     "app-10001",
		VersionID: "v-20260708",
		Region:    "CN",
		Query:     "审核通过但未上线，帮我定位原因",
	})
	if err != nil {
		t.Fatalf("invoke graph: %v", err)
	}

	if report.RootCause != "publish_switch_disabled" {
		t.Fatalf("root cause = %q, want publish_switch_disabled", report.RootCause)
	}
	if report.Conclusion == "" {
		t.Fatal("expected non-empty conclusion")
	}
	if len(report.Trace) != 3 {
		t.Fatalf("trace count = %d, want 3", len(report.Trace))
	}

	got := map[string]bool{}
	for _, item := range report.Trace {
		got[item.Node] = true
		if item.Status != "success" {
			t.Fatalf("node %s status = %s", item.Node, item.Status)
		}
	}
	for _, node := range []string{nodeReviewSnapshot, nodeReleaseSnapshot, nodeApplicationProfile} {
		if !got[node] {
			t.Fatalf("missing trace node %s", node)
		}
	}
}

func TestReviewPassedNotOnlineGraphRequiresVersionID(t *testing.T) {
	ctx := context.Background()
	graph, err := NewReviewPassedNotOnlineGraph(ctx, ReviewPassedNotOnlineDeps{
		Review:      mockReviewService{},
		Release:     mockReleaseService{},
		Application: mockApplicationService{},
	})
	if err != nil {
		t.Fatalf("build graph: %v", err)
	}

	_, err = graph.Invoke(ctx, ReviewPassedNotOnlineInput{AppID: "app-10001"})
	if err == nil {
		t.Fatal("expected missing version_id error")
	}
}

type mockReviewService struct {
	snapshot ReviewSnapshot
	err      error
}

func (m mockReviewService) GetReviewSnapshot(context.Context, string, string) (ReviewSnapshot, error) {
	return m.snapshot, m.err
}

type mockReleaseService struct {
	snapshot ReleaseSnapshot
	err      error
}

func (m mockReleaseService) GetReleaseSnapshot(context.Context, string, string, string) (ReleaseSnapshot, error) {
	return m.snapshot, m.err
}

type mockApplicationService struct {
	profile ApplicationProfile
	err     error
}

func (m mockApplicationService) GetApplicationProfile(context.Context, string, string) (ApplicationProfile, error) {
	return m.profile, m.err
}
