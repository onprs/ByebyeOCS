// Package chaoxing 将独立的 github.com/onprs/ByebyeOCS-Chaoxing 协议包
// 适配为 ByebyeOCS 服务端内部 learning 与 auth 模块所需的接口契约。
package chaoxing

import (
	"context"
	"time"

	pkg "github.com/onprs/ByebyeOCS-Chaoxing"
	"github.com/onprs/ByebyeOCS/server/internal/auth"
	"github.com/onprs/ByebyeOCS/server/internal/learning"
)

// 重导出与业务契约解耦的选项、会话与探针类型，供应用装配与诊断工具直接使用。
type (
	Endpoints           = pkg.Endpoints
	Options             = pkg.Options
	VerifierOptions     = pkg.VerifierOptions
	HTTPExecutorOptions = pkg.HTTPExecutorOptions
	JSONProbeOptions    = pkg.JSONProbeOptions
	ProfileProbeOptions = pkg.ProfileProbeOptions
	SubjectProbe        = pkg.SubjectProbe
	SubjectEvidence     = pkg.SubjectEvidence
	JSONSubjectProbe    = pkg.JSONSubjectProbe
	ProfileSubjectProbe = pkg.ProfileSubjectProbe
	Session             = pkg.Session
	Cookie              = pkg.Cookie
	ResourceCacheStats  = pkg.ResourceCacheStats
	Credentials         = auth.Credentials
	VerifiedSubject     = auth.VerifiedSubject
)

var (
	NewJSONSubjectProbe    = pkg.NewJSONSubjectProbe
	NewProfileSubjectProbe = pkg.NewProfileSubjectProbe
	DecodeSession          = pkg.DecodeSession
)

// Platform 包装独立 chaoxing.Platform，满足主服务的课程发现、核验、测验与封面接口。
type Platform struct {
	inner *pkg.Platform
}

func NewPlatform(options Options) (*Platform, error) {
	inner, err := pkg.NewPlatform(options)
	if err != nil {
		return nil, err
	}
	return &Platform{inner: inner}, nil
}

func (p *Platform) Capabilities() learning.PlatformCapabilities {
	return toLearningPlatformCapabilities(p.inner.Capabilities())
}

func (p *Platform) ListCourses(ctx context.Context, sessionBytes []byte) ([]learning.PlatformCourse, error) {
	courses, err := p.inner.ListCourses(ctx, sessionBytes)
	if err != nil {
		return nil, convertError(err)
	}
	return toLearningCourses(courses), nil
}

func (p *Platform) DiscoverCourse(ctx context.Context, sessionBytes []byte, course learning.PlatformCourseRef) (learning.PlatformCourseSnapshot, error) {
	snapshot, err := p.inner.DiscoverCourse(ctx, sessionBytes, fromLearningCourseRef(course))
	if err != nil {
		return learning.PlatformCourseSnapshot{}, convertError(err)
	}
	return toLearningCourseSnapshot(snapshot), nil
}

func (p *Platform) DiscoverCourseWithHint(ctx context.Context, sessionBytes []byte, course learning.PlatformCourseRef, hint learning.CourseStructureHint) (learning.PlatformCourseSnapshot, error) {
	snapshot, err := p.inner.DiscoverCourseWithHint(ctx, sessionBytes, fromLearningCourseRef(course), fromLearningStructureHint(hint))
	if err != nil {
		return learning.PlatformCourseSnapshot{}, convertError(err)
	}
	return toLearningCourseSnapshot(snapshot), nil
}

func (p *Platform) CheckTask(ctx context.Context, sessionBytes []byte, ref learning.PlatformTaskRef) (learning.PlatformCheck, error) {
	check, err := p.inner.CheckTask(ctx, sessionBytes, fromLearningTaskRef(ref))
	if err != nil {
		return toLearningPlatformCheck(check), convertError(err)
	}
	return toLearningPlatformCheck(check), nil
}

func (p *Platform) Verify(ctx context.Context, request learning.VerificationRequest) (learning.PlatformCheck, error) {
	check, err := p.inner.Verify(ctx, pkg.VerificationRequest{
		Session: request.Session,
		Task:    fromLearningTaskRef(request.Task),
	})
	if err != nil {
		return toLearningPlatformCheck(check), convertError(err)
	}
	return toLearningPlatformCheck(check), nil
}

func (p *Platform) FetchCourseCover(ctx context.Context, source string) (learning.CourseCoverImage, error) {
	image, err := p.inner.FetchCourseCover(ctx, source)
	if err != nil {
		return learning.CourseCoverImage{}, convertError(err)
	}
	return learning.CourseCoverImage{Bytes: image.Bytes}, nil
}

func (p *Platform) BeginSession(ctx context.Context, raw []byte) (context.Context, func(), error) {
	scopedCtx, cleanup, err := p.inner.BeginSession(ctx, raw)
	if err != nil {
		return ctx, nil, convertError(err)
	}
	return scopedCtx, cleanup, nil
}

func (p *Platform) BeginWorkSession(ctx context.Context, raw []byte) (context.Context, func(), error) {
	scopedCtx, cleanup, err := p.inner.BeginWorkSession(ctx, raw)
	if err != nil {
		return ctx, nil, convertError(err)
	}
	return scopedCtx, cleanup, nil
}

func (p *Platform) ReadWork(ctx context.Context, sessionBytes []byte, task learning.PlatformTaskRef) (learning.WorkSheet, error) {
	sheet, err := p.inner.ReadWork(ctx, sessionBytes, fromLearningTaskRef(task))
	if err != nil {
		return learning.WorkSheet{}, convertError(err)
	}
	return toLearningWorkSheet(sheet), nil
}

func (p *Platform) SubmitWork(ctx context.Context, sessionBytes []byte, task learning.PlatformTaskRef, fingerprint string, answers []learning.WorkAnswer, beforePost func(context.Context) error) (learning.WorkSubmission, error) {
	submission, err := p.inner.SubmitWork(ctx, sessionBytes, fromLearningTaskRef(task), fingerprint, fromLearningWorkAnswers(answers), beforePost)
	if err != nil {
		return learning.WorkSubmission{}, convertError(err)
	}
	return learning.WorkSubmission{
		Accepted:         submission.Accepted,
		AlreadySubmitted: submission.AlreadySubmitted,
	}, nil
}

func (p *Platform) SetResourceCache(store learning.CourseResourceCache) {
	p.inner.SetResourceCache(store)
}

func (p *Platform) ResourceCacheStats() ResourceCacheStats {
	return p.inner.ResourceCacheStats()
}

func (p *Platform) CurrentRequestInterval() time.Duration {
	return p.inner.CurrentRequestInterval()
}

func (p *Platform) CurrentRequestThrottles() int64 {
	return p.inner.CurrentRequestThrottles()
}

func (p *Platform) CurrentRequestCount() int64 {
	return p.inner.CurrentRequestCount()
}

// HTTPExecutor 包装独立 chaoxing.HTTPExecutor，满足 learning.Executor 接口。
type HTTPExecutor struct {
	inner *pkg.HTTPExecutor
}

func NewHTTPExecutor(options HTTPExecutorOptions) (*HTTPExecutor, error) {
	inner, err := pkg.NewHTTPExecutor(options)
	if err != nil {
		return nil, err
	}
	return &HTTPExecutor{inner: inner}, nil
}

func (e *HTTPExecutor) Capabilities() learning.ExecutorCapabilities {
	return toLearningExecutorCapabilities(e.inner.Capabilities())
}

func (e *HTTPExecutor) Execute(ctx context.Context, request learning.ExecutionRequest) (learning.ExecutionResult, error) {
	req := pkg.ExecutionRequest{
		Session:              request.Session,
		TaskKind:             request.TaskKind,
		Task:                 fromLearningTaskRef(request.Task),
		MediaDurationSeconds: request.MediaDurationSeconds,
		StopRequested:        request.StopRequested,
	}
	if request.ReportObservation != nil {
		req.ReportObservation = func(obsCtx context.Context, obs pkg.Observation) error {
			return request.ReportObservation(obsCtx, toLearningObservation(obs))
		}
	}
	result, err := e.inner.Execute(ctx, req)
	return toLearningExecutionResult(result), convertError(err)
}

// Verifier 包装独立 chaoxing.Verifier，满足 auth.Verifier 接口。
type Verifier struct {
	inner *pkg.Verifier
}

func NewVerifier(options VerifierOptions) (*Verifier, error) {
	inner, err := pkg.NewVerifier(options)
	if err != nil {
		return nil, err
	}
	return &Verifier{inner: inner}, nil
}

func (v *Verifier) Verify(ctx context.Context, credentials auth.Credentials) (auth.VerifiedSubject, error) {
	subject, err := v.inner.Verify(ctx, pkg.Credentials{
		School:       credentials.School,
		Account:      credentials.Account,
		Password:     credentials.Password,
		Verification: credentials.Verification,
	})
	if err != nil {
		return auth.VerifiedSubject{}, convertError(err)
	}
	return auth.VerifiedSubject{
		Provider:    subject.Provider,
		Namespace:   subject.Namespace,
		Subject:     subject.Subject,
		DisplayName: subject.DisplayName,
		School:      subject.School,
		Session:     subject.Session,
		ExpiresAt:   subject.ExpiresAt,
	}, nil
}

var (
	_ learning.Platform              = (*Platform)(nil)
	_ learning.Verifier              = (*Platform)(nil)
	_ learning.CourseCoverPlatform   = (*Platform)(nil)
	_ learning.HintedPlatform        = (*Platform)(nil)
	_ learning.ScopedSessionPlatform = (*Platform)(nil)
	_ learning.WorkSessionPlatform   = (*Platform)(nil)
	_ learning.WorkPlatform          = (*Platform)(nil)
	_ learning.ResourceCachePlatform = (*Platform)(nil)
	_ interface {
		CurrentRequestInterval() time.Duration
		CurrentRequestThrottles() int64
		CurrentRequestCount() int64
	} = (*Platform)(nil)
	_ learning.Executor = (*HTTPExecutor)(nil)
	_ auth.Verifier     = (*Verifier)(nil)
)
