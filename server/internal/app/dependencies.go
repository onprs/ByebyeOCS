package app

import (
	"strings"
	"time"

	"github.com/onprs/ByebyeOCS/server/internal/adapters/chaoxing"
	"github.com/onprs/ByebyeOCS/server/internal/adapters/chaoxing/authbridge"
	"github.com/onprs/ByebyeOCS/server/internal/learning"
	"github.com/onprs/ByebyeOCS/server/internal/payments"
	"github.com/onprs/ByebyeOCS/server/internal/platform/config"
	"github.com/onprs/ByebyeOCS/server/internal/platform/fault"
	"github.com/onprs/ByebyeOCS/server/internal/platform/runtimeconfig"
	"github.com/onprs/ByebyeOCS/server/internal/questions"
)

func defaultDependencies(cfg config.Config) (Dependencies, error) {
	result := Dependencies{Settings: runtimeconfig.NewLearning(cfg.Learning.GlobalConcurrency,
		cfg.Learning.AccountConcurrency, cfg.Learning.ChapterConcurrency, cfg.Learning.RequestInterval,
		cfg.Learning.RequestIntervalFloor)}
	if !cfg.Auth.Enabled {
		return result, nil
	}
	if cfg.Payments.Enabled {
		provider, err := payments.NewZPay(payments.ZPayConfig{MerchantID: cfg.Payments.MerchantID, Key: cfg.Payments.Key, NotifyURL: cfg.Payments.NotifyURL, ReturnURL: cfg.Payments.ReturnURL})
		if err != nil {
			return result, err
		}
		result.PaymentProvider = provider
	}
	if cfg.Questions.Enabled {
		fork, err := questions.NewHTTPFork(cfg.Questions.URL, cfg.Questions.Token, cfg.Questions.Timeout)
		if err != nil {
			return result, err
		}
		result.Fork = fork
	}
	if localVerifier, enabled, err := localDevLoginVerifier(cfg); err != nil {
		return result, err
	} else if enabled {
		result.Verifier = localVerifier
	} else if cfg.Learning.Enabled {
		allowFakeIP := cfg.Mode == "development" && cfg.Learning.AllowFakeIP
		var probe chaoxing.SubjectProbe
		if strings.EqualFold(strings.TrimSpace(cfg.Learning.SubjectProbeFormat), "profile") {
			profile, err := chaoxing.NewProfileSubjectProbe(chaoxing.ProfileProbeOptions{
				Enabled: true, AccountURL: cfg.Learning.SubjectProbeURL, SchoolURL: cfg.Learning.SchoolProbeURL,
				Namespace: cfg.Learning.SubjectNamespace, EvidenceRef: cfg.Learning.AuthorizationReference,
				TTL: time.Duration(cfg.Learning.SubjectTTLHours) * time.Hour, Runtime: result.Settings,
				AllowFakeIP: allowFakeIP,
			})
			if err != nil {
				return result, fault.New("config_invalid", "账户资料探针配置无效")
			}
			probe = profile
		} else {
			jsonProbe, err := chaoxing.NewJSONSubjectProbe(chaoxing.JSONProbeOptions{Enabled: true, Endpoint: cfg.Learning.SubjectProbeURL, Method: cfg.Learning.SubjectProbeMethod, Namespace: cfg.Learning.SubjectNamespace, EvidenceRef: cfg.Learning.AuthorizationReference, SubjectPath: cfg.Learning.SubjectPath, ExpiresAtPath: cfg.Learning.SessionExpiryPath, ExpiresAtFormat: cfg.Learning.SessionExpiryFormat, DisplayNamePath: cfg.Learning.DisplayNamePath, SchoolPath: cfg.Learning.SchoolPath, Runtime: result.Settings, AllowFakeIP: allowFakeIP})
			if err != nil {
				return result, fault.New("config_invalid", "可信平台会话探针配置无效")
			}
			probe = jsonProbe
		}
		verifierOpts := chaoxing.VerifierOptions{Enabled: true, LoginEnabled: true, ReadOnlyAuthorized: true, Namespace: cfg.Learning.SubjectNamespace, EvidenceRef: cfg.Learning.AuthorizationReference, SubjectProbe: probe}
		verifierOpts.AllowFakeIP = allowFakeIP
		verifier, err := chaoxing.NewVerifier(verifierOpts)
		if err != nil {
			return result, fault.New("config_invalid", "平台登录验证器配置无效")
		}
		result.Verifier = authbridge.AuthVerifier{Verifier: verifier}
		platformOpts := chaoxing.Options{ReadOnlyEnabled: true, RequestInterval: cfg.Learning.RequestInterval, DiscoverConcurrency: cfg.Learning.ChapterConcurrency, Runtime: result.Settings}
		platformOpts.AllowFakeIP = allowFakeIP
		platform, err := chaoxing.NewPlatform(platformOpts)
		if err != nil {
			return result, fault.New("config_invalid", "原生课程读取适配配置无效")
		}
		result.Platform = platform
	}
	executor, err := buildExecutor(cfg, result.Settings)
	if err != nil {
		return result, err
	}
	result.Executor = executor
	return result, nil
}
func buildExecutor(cfg config.Config, settings *runtimeconfig.Learning) (learning.Executor, error) {
	if !cfg.Learning.ExecutionEnabled {
		return nil, nil
	}
	execOpts := chaoxing.HTTPExecutorOptions{Enabled: true, Authorized: cfg.Learning.ExecutionEvidenceReference != "", Concurrency: 256, RequestInterval: cfg.Learning.RequestInterval, Runtime: settings}
	execOpts.AllowFakeIP = cfg.Mode == "development" && cfg.Learning.AllowFakeIP
	executor, err := chaoxing.NewHTTPExecutor(execOpts)
	if err != nil {
		return nil, fault.New("not_configured", "原生请求执行配置无效")
	}
	return executor, nil
}
