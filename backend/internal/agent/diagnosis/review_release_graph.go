package diagnosis

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cloudwego/eino/compose"
)

const (
	nodeParseRequest       = "parse_request"
	nodeReviewSnapshot     = "review_snapshot"
	nodeReleaseSnapshot    = "release_snapshot"
	nodeApplicationProfile = "application_profile"
	nodeDiagnose           = "diagnose"
)

// ReviewPassedNotOnlineInput is the stable input contract for the high-frequency
// "review passed but not online" diagnostic graph.
type ReviewPassedNotOnlineInput struct {
	AppID     string
	VersionID string
	Region    string
	Query     string
}

type ReviewPassedNotOnlineReport struct {
	AppID       string
	VersionID   string
	Region      string
	RootCause   string
	Conclusion  string
	Evidences   []Evidence
	NextActions []string
	Trace       []TaskTrace
}

type Evidence struct {
	Domain string
	Name   string
	Value  string
}

type TaskTrace struct {
	Node      string
	Status    string
	StartedAt time.Time
	EndedAt   time.Time
	Error     string
}

type ReviewSnapshot struct {
	Status    string
	Opinion   string
	PassedAt  time.Time
	Reviewer  string
	RequestID string
}

type ReleaseSnapshot struct {
	OnlineStatus    string
	PublishSwitch   bool
	ReleaseStrategy string
	BlockReason     string
	ConfigVersion   string
}

type ApplicationProfile struct {
	AppName       string
	AppStatus     string
	VersionStatus string
	PackageStatus string
	Regions       []string
}

type ReviewService interface {
	GetReviewSnapshot(ctx context.Context, appID, versionID string) (ReviewSnapshot, error)
}

type ReleaseService interface {
	GetReleaseSnapshot(ctx context.Context, appID, versionID, region string) (ReleaseSnapshot, error)
}

type ApplicationService interface {
	GetApplicationProfile(ctx context.Context, appID, versionID string) (ApplicationProfile, error)
}

type ReviewPassedNotOnlineDeps struct {
	Review      ReviewService
	Release     ReleaseService
	Application ApplicationService
}

type reviewPassedNotOnlineState struct {
	Input       ReviewPassedNotOnlineInput
	Review      *ReviewSnapshot
	Release     *ReleaseSnapshot
	Application *ApplicationProfile
	Trace       []TaskTrace
}

// NewReviewPassedNotOnlineGraph builds a fixed Eino Graph for the high-frequency
// business task: "the version has passed review, but users still cannot see it online".
//
// Graph shape:
// START -> parse_request
// parse_request -> review_snapshot, release_snapshot, application_profile
// review_snapshot + release_snapshot + application_profile -> diagnose -> END
func NewReviewPassedNotOnlineGraph(ctx context.Context, deps ReviewPassedNotOnlineDeps) (compose.Runnable[ReviewPassedNotOnlineInput, ReviewPassedNotOnlineReport], error) {
	if deps.Review == nil {
		return nil, fmt.Errorf("review service is required")
	}
	if deps.Release == nil {
		return nil, fmt.Errorf("release service is required")
	}
	if deps.Application == nil {
		return nil, fmt.Errorf("application service is required")
	}

	g := compose.NewGraph[ReviewPassedNotOnlineInput, ReviewPassedNotOnlineReport](
		compose.WithGenLocalState(func(context.Context) *reviewPassedNotOnlineState {
			return &reviewPassedNotOnlineState{}
		}),
	)

	if err := g.AddLambdaNode(nodeParseRequest, compose.InvokableLambda(parseReviewPassedNotOnlineRequest)); err != nil {
		return nil, err
	}
	if err := g.AddLambdaNode(nodeReviewSnapshot, compose.InvokableLambda(func(ctx context.Context, in ReviewPassedNotOnlineInput) (map[string]any, error) {
		return traceNode(ctx, nodeReviewSnapshot, func() (ReviewSnapshot, error) {
			return deps.Review.GetReviewSnapshot(ctx, in.AppID, in.VersionID)
		})
	}), compose.WithStatePostHandler(func(ctx context.Context, out map[string]any, state *reviewPassedNotOnlineState) (map[string]any, error) {
		snapshot, ok := out["review"].(ReviewSnapshot)
		if !ok {
			return out, fmt.Errorf("review snapshot is missing")
		}
		state.Review = &snapshot
		return out, nil
	})); err != nil {
		return nil, err
	}
	if err := g.AddLambdaNode(nodeReleaseSnapshot, compose.InvokableLambda(func(ctx context.Context, in ReviewPassedNotOnlineInput) (map[string]any, error) {
		return traceNode(ctx, nodeReleaseSnapshot, func() (ReleaseSnapshot, error) {
			return deps.Release.GetReleaseSnapshot(ctx, in.AppID, in.VersionID, in.Region)
		})
	}), compose.WithStatePostHandler(func(ctx context.Context, out map[string]any, state *reviewPassedNotOnlineState) (map[string]any, error) {
		snapshot, ok := out["release"].(ReleaseSnapshot)
		if !ok {
			return out, fmt.Errorf("release snapshot is missing")
		}
		state.Release = &snapshot
		return out, nil
	})); err != nil {
		return nil, err
	}
	if err := g.AddLambdaNode(nodeApplicationProfile, compose.InvokableLambda(func(ctx context.Context, in ReviewPassedNotOnlineInput) (map[string]any, error) {
		return traceNode(ctx, nodeApplicationProfile, func() (ApplicationProfile, error) {
			return deps.Application.GetApplicationProfile(ctx, in.AppID, in.VersionID)
		})
	}), compose.WithStatePostHandler(func(ctx context.Context, out map[string]any, state *reviewPassedNotOnlineState) (map[string]any, error) {
		profile, ok := out["application"].(ApplicationProfile)
		if !ok {
			return out, fmt.Errorf("application profile is missing")
		}
		state.Application = &profile
		return out, nil
	})); err != nil {
		return nil, err
	}
	if err := g.AddLambdaNode(nodeDiagnose, compose.InvokableLambda(diagnoseReviewPassedNotOnline)); err != nil {
		return nil, err
	}

	if err := g.AddEdge(compose.START, nodeParseRequest); err != nil {
		return nil, err
	}
	if err := g.AddBranch(nodeParseRequest, compose.NewGraphMultiBranch(func(context.Context, ReviewPassedNotOnlineInput) (map[string]bool, error) {
		return map[string]bool{
			nodeReviewSnapshot:     true,
			nodeReleaseSnapshot:    true,
			nodeApplicationProfile: true,
		}, nil
	}, map[string]bool{
		nodeReviewSnapshot:     true,
		nodeReleaseSnapshot:    true,
		nodeApplicationProfile: true,
	})); err != nil {
		return nil, err
	}
	if err := g.AddEdge(nodeReviewSnapshot, nodeDiagnose); err != nil {
		return nil, err
	}
	if err := g.AddEdge(nodeReleaseSnapshot, nodeDiagnose); err != nil {
		return nil, err
	}
	if err := g.AddEdge(nodeApplicationProfile, nodeDiagnose); err != nil {
		return nil, err
	}
	if err := g.AddEdge(nodeDiagnose, compose.END); err != nil {
		return nil, err
	}

	return g.Compile(ctx,
		compose.WithGraphName("review_passed_not_online_diagnosis"),
		compose.WithNodeTriggerMode(compose.AllPredecessor),
	)
}

func parseReviewPassedNotOnlineRequest(ctx context.Context, in ReviewPassedNotOnlineInput) (ReviewPassedNotOnlineInput, error) {
	out := in
	out.AppID = strings.TrimSpace(out.AppID)
	out.VersionID = strings.TrimSpace(out.VersionID)
	out.Region = strings.TrimSpace(out.Region)
	if out.Region == "" {
		out.Region = "default"
	}
	if out.AppID == "" {
		return out, fmt.Errorf("app_id is required")
	}
	if out.VersionID == "" {
		return out, fmt.Errorf("version_id is required")
	}
	err := compose.ProcessState[*reviewPassedNotOnlineState](ctx, func(ctx context.Context, state *reviewPassedNotOnlineState) error {
		state.Input = out
		return nil
	})
	return out, err
}

func diagnoseReviewPassedNotOnline(ctx context.Context, _ map[string]any) (ReviewPassedNotOnlineReport, error) {
	var state *reviewPassedNotOnlineState
	if err := compose.ProcessState[*reviewPassedNotOnlineState](ctx, func(ctx context.Context, s *reviewPassedNotOnlineState) error {
		state = s
		return nil
	}); err != nil {
		return ReviewPassedNotOnlineReport{}, err
	}

	if state.Review == nil || state.Release == nil || state.Application == nil {
		return ReviewPassedNotOnlineReport{}, fmt.Errorf("diagnosis context is incomplete")
	}

	report := ReviewPassedNotOnlineReport{
		AppID:     state.Input.AppID,
		VersionID: state.Input.VersionID,
		Region:    state.Input.Region,
		Evidences: []Evidence{
			{Domain: "review", Name: "status", Value: state.Review.Status},
			{Domain: "review", Name: "opinion", Value: state.Review.Opinion},
			{Domain: "release", Name: "online_status", Value: state.Release.OnlineStatus},
			{Domain: "release", Name: "publish_switch", Value: fmt.Sprintf("%t", state.Release.PublishSwitch)},
			{Domain: "release", Name: "block_reason", Value: state.Release.BlockReason},
			{Domain: "application", Name: "app_status", Value: state.Application.AppStatus},
			{Domain: "application", Name: "version_status", Value: state.Application.VersionStatus},
			{Domain: "application", Name: "package_status", Value: state.Application.PackageStatus},
		},
		Trace: append([]TaskTrace(nil), state.Trace...),
	}

	switch {
	case !strings.EqualFold(state.Review.Status, "passed"):
		report.RootCause = "review_not_passed"
		report.Conclusion = "版本尚未审核通过，上线链路被审核状态阻断。"
		report.NextActions = []string{"查看审核意见并修复问题", "重新提交审核"}
	case !strings.EqualFold(state.Application.AppStatus, "active"):
		report.RootCause = "application_inactive"
		report.Conclusion = "应用主体状态不是 active，即使版本审核通过也不会对外上线。"
		report.NextActions = []string{"恢复应用主体状态", "确认应用没有被下架或冻结"}
	case !strings.EqualFold(state.Application.VersionStatus, "approved"):
		report.RootCause = "version_not_approved"
		report.Conclusion = "版本状态尚未流转为 approved，审核状态与版本状态存在不同步。"
		report.NextActions = []string{"触发版本状态同步", "检查审核回调或状态机补偿任务"}
	case !strings.EqualFold(state.Application.PackageStatus, "ready"):
		report.RootCause = "package_not_ready"
		report.Conclusion = "包体状态未就绪，发布链路无法把该版本推到线上。"
		report.NextActions = []string{"重新校验包体", "检查签名、加固、分发产物生成状态"}
	case !state.Release.PublishSwitch:
		report.RootCause = "publish_switch_disabled"
		report.Conclusion = "审核已通过，但发布开关关闭，因此版本没有进入线上分发。"
		report.NextActions = []string{"打开发布开关", "重新执行发布配置同步", "观察线上状态是否变为 online"}
	case state.Release.BlockReason != "":
		report.RootCause = "release_blocked"
		report.Conclusion = "发布配置存在阻断原因：" + state.Release.BlockReason
		report.NextActions = []string{"处理发布阻断原因", "重新触发发布任务"}
	case !strings.EqualFold(state.Release.OnlineStatus, "online"):
		report.RootCause = "release_not_online"
		report.Conclusion = "审核与基础状态正常，但发布状态还没有完成线上流转。"
		report.NextActions = []string{"检查发布任务队列", "检查灰度或区域配置", "重试发布同步"}
	default:
		report.RootCause = "no_blocker_found"
		report.Conclusion = "审核、应用、版本和发布状态都正常，建议继续排查缓存、渠道同步或端侧可见性。"
		report.NextActions = []string{"刷新渠道缓存", "检查区域可见性", "用真实用户视角验证下载入口"}
	}

	return report, nil
}

func traceNode[T any](ctx context.Context, node string, fn func() (T, error)) (map[string]any, error) {
	startedAt := time.Now()
	out, err := fn()
	endedAt := time.Now()
	status := "success"
	errText := ""
	if err != nil {
		status = "failed"
		errText = err.Error()
	}
	stateErr := compose.ProcessState[*reviewPassedNotOnlineState](ctx, func(ctx context.Context, state *reviewPassedNotOnlineState) error {
		state.Trace = append(state.Trace, TaskTrace{
			Node:      node,
			Status:    status,
			StartedAt: startedAt,
			EndedAt:   endedAt,
			Error:     errText,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if stateErr != nil {
		return nil, stateErr
	}
	switch node {
	case nodeReviewSnapshot:
		return map[string]any{"review": out}, nil
	case nodeReleaseSnapshot:
		return map[string]any{"release": out}, nil
	case nodeApplicationProfile:
		return map[string]any{"application": out}, nil
	default:
		return map[string]any{node: out}, nil
	}
}
