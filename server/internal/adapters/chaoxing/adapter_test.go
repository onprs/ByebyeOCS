package chaoxing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	pkg "github.com/onprs/ByebyeOCS-Chaoxing"
	"github.com/onprs/ByebyeOCS-Chaoxing/chaoxingtest"
	"github.com/onprs/ByebyeOCS/server/internal/auth"
	"github.com/onprs/ByebyeOCS/server/internal/learning"
	"github.com/onprs/ByebyeOCS/server/internal/platform/runtimeconfig"
)

func TestConvertErrorMapsCredentialsAndFailures(t *testing.T) {
	if !errors.Is(convertError(pkg.ErrInvalidCredentials), auth.ErrInvalidCredentials) {
		t.Fatal("凭据拒绝未映射为 auth.ErrInvalidCredentials")
	}
	src := &pkg.Failure{
		Code:       "quiz_closed",
		Class:      pkg.FailurePlatformClosed,
		RetryAfter: 15 * time.Second,
		Detail:     "测验已关闭",
	}
	mapped := convertError(src)
	var failure *learning.Failure
	if !errors.As(mapped, &failure) || failure.Code != "quiz_closed" ||
		failure.Class != learning.FailurePlatformClosed || failure.RetryAfter != 15*time.Second || failure.Detail != "测验已关闭" {
		t.Fatalf("失败分类未无损转换: %+v", mapped)
	}
	alreadyLearning := learning.Fail(learning.FailureStopped, "已停止")
	if convertError(alreadyLearning) != alreadyLearning {
		t.Fatal("既有 learning.Failure 不应被改写")
	}
}

func TestAdapterBridgesPlatformRuntimePacingAndCourses(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/courselist":
			fmt.Fprint(w, `<a href="https://mooc1.chaoxing.com/visit/stucoursemiddle?courseid=101&clazzid=202&cpi=303">进入</a><span class="course-name" title="适配桥接课程"></span>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	settings := runtimeconfig.NewLearning(4, 2, 6, 100*time.Millisecond, 50*time.Millisecond)
	opts := Options{
		ReadOnlyEnabled:     true,
		RequestInterval:     100 * time.Millisecond,
		DiscoverConcurrency: 6,
		Runtime:             settings,
		Endpoints:           Endpoints{CourseList: server.URL + "/courselist"},
	}
	opts.AllowedHosts = []string{"127.0.0.1"}
	inner, err := chaoxingtest.NewPlatform(t, opts, func(jar http.CookieJar) *http.Client {
		return &http.Client{Jar: jar, Transport: server.Client().Transport}
	})
	if err != nil {
		t.Fatal(err)
	}
	platform := &Platform{inner: inner}
	session := chaoxingtest.EncodeSession(t, Session{
		Cookies:    []Cookie{{Name: "UID", Value: "opaque", Domain: "127.0.0.1", Path: "/", Secure: true}},
		UserAgent:  "adapter-test",
		Authorized: true,
	})
	courses, err := platform.ListCourses(context.Background(), session)
	if err != nil || len(courses) != 1 || courses[0].Title != "适配桥接课程" {
		t.Fatalf("薄适配层课程读取异常: %+v / %v", courses, err)
	}
	if platform.CurrentRequestCount() < 1 || platform.CurrentRequestInterval() != 100*time.Millisecond {
		t.Fatalf("运行节奏观测未透传: count=%d interval=%v", platform.CurrentRequestCount(), platform.CurrentRequestInterval())
	}
}

func TestAdapterVerifierMapsInvalidCredentialsAndFailure(t *testing.T) {
	verifier, err := NewVerifier(VerifierOptions{
		Enabled:            true,
		LoginEnabled:       true,
		ReadOnlyAuthorized: true,
		Namespace:          "ns",
		EvidenceRef:        "ref",
		SubjectProbe:       &JSONSubjectProbe{},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = verifier.Verify(context.Background(), auth.Credentials{})
	var failure *learning.Failure
	if !errors.As(err, &failure) || failure.Class != learning.FailureVerificationNeeded {
		t.Fatalf("空凭据未返回 learning.FailureVerificationNeeded: %v", err)
	}
}

func TestAdapterHTTPExecutorCapabilities(t *testing.T) {
	executor, err := NewHTTPExecutor(HTTPExecutorOptions{
		Enabled:    true,
		Authorized: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	caps := executor.Capabilities()
	if !caps.Enabled || !caps.Supports("video") || !caps.Supports("audio") || !caps.Supports("document") || caps.ProducesMediaEvidence {
		t.Fatalf("HTTPExecutor 能力映射异常: %+v", caps)
	}
}
