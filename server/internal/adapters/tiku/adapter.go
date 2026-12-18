// Package tikuadapter 将独立核心库 github.com/onprs/ByebyeOCS-Tiku 与主库 PG 存储、
// 公开模型目录和维护面板装配为进程内嵌入运行时，实现 questions.ForkClient 契约。
package tikuadapter

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	tiku "github.com/onprs/ByebyeOCS-Tiku"
	"github.com/onprs/ByebyeOCS/server/internal/platform/fault"
	"github.com/onprs/ByebyeOCS/server/internal/questions"
	tikucatalog "github.com/onprs/ByebyeOCS/server/internal/tiku/catalog"
	tikuconfig "github.com/onprs/ByebyeOCS/server/internal/tiku/config"
	tikupanel "github.com/onprs/ByebyeOCS/server/internal/tiku/panel"
	tikustore "github.com/onprs/ByebyeOCS/server/internal/tiku/store"
)

// Options 控制进程内题库运行时的加载与安全边界。
type Options struct {
	ConfigFile  string
	Config      *tikuconfig.Config
	Development bool
	AllowFakeIP bool
}

// Embedded 是内嵌在主服务进程中的完整题库运行时（共享主库连接池与 tiku schema）。
type Embedded struct {
	cfg      *tikuconfig.Config
	store    *tikustore.Store
	registry *tiku.Registry
	engine   *tiku.Engine
	catalog  *tikucatalog.Service
	panel    *tikupanel.Handler
}

var _ questions.ForkClient = (*Embedded)(nil)

// NewEmbedded 从配置与主数据库连接池构造内嵌题库运行时。
func NewEmbedded(pool *pgxpool.Pool, opts Options) (*Embedded, error) {
	if pool == nil {
		return nil, fault.New("service_unavailable", "内嵌题库要求数据库连接池")
	}
	cfg := opts.Config
	if cfg == nil {
		if opts.ConfigFile == "" {
			return nil, fault.New("config_invalid", "启用题库时必须配置 questions.config_file")
		}
		loaded, err := tikuconfig.Load(opts.ConfigFile)
		if err != nil {
			return nil, fault.New("config_invalid", err.Error())
		}
		cfg = loaded
	} else if err := cfg.Validate(); err != nil {
		return nil, fault.New("config_invalid", err.Error())
	}
	if !opts.Development {
		if cfg.AllowLoopbackUpstreams {
			return nil, fault.New("config_invalid", "生产模式禁止启用 allow_loopback_upstreams")
		}
		if cfg.Panel.LocalAutoLogin {
			return nil, fault.New("config_invalid", "生产模式禁止启用题库面板本地自动登录")
		}
	}
	keys, err := tikuconfig.LoadModelKeys(cfg.Models)
	if err != nil {
		return nil, fault.New("config_invalid", err.Error())
	}
	if _, err := tikupanel.LoadCredentials(cfg.Panel); err != nil {
		return nil, fault.New("config_invalid", err.Error())
	}
	allowFakeIP := opts.Development && cfg.AllowLoopbackUpstreams && opts.AllowFakeIP
	client, err := tiku.NewClient(tiku.ClientOptions{
		AllowLoopback: cfg.AllowLoopbackUpstreams,
		AllowFakeIP:   allowFakeIP,
		CAFile:        cfg.UpstreamCAFile,
		Timeout:       cfg.Timeout(),
	})
	if err != nil {
		return nil, fault.New("config_invalid", err.Error())
	}
	st := tikustore.New(pool)
	registry := tiku.NewRegistry(tikuconfig.ToRuntimeModels(cfg.Models), keys)
	engine, err := tiku.NewEngine(tiku.Options{
		Registry: registry,
		Client:   client,
		Store:    st,
		Limits: tiku.Limits{
			MaxImages:       cfg.Limits.MaxImages,
			MaxImageBytes:   cfg.Limits.MaxImageBytes,
			MaxImagePixels:  cfg.Limits.MaxImagePixels,
			MaxAudios:       cfg.Limits.MaxAudios,
			MaxAudioBytes:   cfg.Limits.MaxAudioBytes,
			MaxOutputTokens: cfg.Limits.MaxOutputTokens,
			Concurrency:     cfg.Limits.Concurrency,
			Timeout:         cfg.Timeout(),
		},
		Cache: tiku.CacheOptions{
			TTLDays:       cfg.Cache.TTLDays,
			MaxTTLDays:    cfg.Cache.MaxTTLDays,
			SharedEnabled: cfg.Cache.SharedEnabled,
		},
		PromptVersion:        cfg.PromptVersion,
		NormalizationVersion: cfg.NormalizationVersion,
		DefaultModelID:       cfg.DefaultModelID,
		CaptionModelID:       cfg.CaptionModelID,
		AudioModelID:         cfg.AudioModelID,
	})
	if err != nil {
		return nil, fault.New("service_unavailable", err.Error())
	}
	cat := tikucatalog.NewWithRegistry(cfg, pool, registry)
	var panelHandler *tikupanel.Handler
	if cfg.Panel.Enabled {
		panelHandler, err = tikupanel.New(cfg, engine, st, registry)
		if err != nil {
			return nil, fault.New("config_invalid", err.Error())
		}
	}
	return &Embedded{
		cfg:      cfg,
		store:    st,
		registry: registry,
		engine:   engine,
		catalog:  cat,
		panel:    panelHandler,
	}, nil
}

// PanelHandler 返回内嵌维护面板的 HTTP 处理器；未启用时返回 nil。
func (e *Embedded) PanelHandler() http.Handler {
	if e == nil || e.panel == nil {
		return nil
	}
	return e.panel
}

// WarmPricingReference 后台预热面板参考价目录与汇率缓存。
func (e *Embedded) WarmPricingReference(ctx context.Context) {
	if e == nil || e.panel == nil {
		return
	}
	e.panel.WarmPricingReference(ctx)
}

// Cleanup 执行一批次过期缓存、转写缓存、幂等响应载荷、答案原文、调用明细与面板审计清理。
func (e *Embedded) Cleanup(ctx context.Context) (tikustore.CleanupResult, error) {
	if e == nil {
		return tikustore.CleanupResult{}, nil
	}
	return e.store.Cleanup(ctx, time.Now(), e.cfg.IdempotencyRetention())
}

func (e *Embedded) Engine() *tiku.Engine          { return e.engine }
func (e *Embedded) Store() *tikustore.Store       { return e.store }
func (e *Embedded) Catalog() *tikucatalog.Service { return e.catalog }
func (e *Embedded) Registry() *tiku.Registry      { return e.registry }

func (e *Embedded) Answer(ctx context.Context, request questions.ForkAnswerRequest, idempotencyKey string) (questions.ForkAnswerResponse, error) {
	req := tiku.Request{
		RequestID:       request.RequestID,
		ModelOfferingID: request.ModelOfferingID,
		Mode:            request.Mode,
		CacheScope:      request.CacheScope,
		CacheScopeKey:   request.CacheScopeKey,
		Question: tiku.QuestionInput{
			Title:   request.Question.Title,
			Options: request.Question.Options,
			Type:    request.Question.Type,
			Images:  request.Question.Images,
			Audios:  request.Question.Audios,
		},
		Budget: tiku.Budget{MaxOutputTokens: request.Budget.MaxOutputTokens},
	}
	if request.CachePolicy != nil {
		req.CachePolicy = &tiku.CachePolicy{
			Allow:   request.CachePolicy.Allow,
			TTLDays: request.CachePolicy.TTLDays,
		}
	}
	resp, err := e.engine.Answer(ctx, req, idempotencyKey)
	if err != nil {
		return questions.ForkAnswerResponse{}, mapError(err)
	}
	return convertResponse(resp), nil
}

func (e *Embedded) Offerings(ctx context.Context) ([]questions.ForkOffering, error) {
	items, err := e.catalog.List(ctx)
	if err != nil {
		return nil, &questions.ForkError{Code: "service_unavailable", Message: "无法读取题库模型目录", Status: 503, Retryable: true}
	}
	result := make([]questions.ForkOffering, 0, len(items))
	for _, item := range items {
		result = append(result, convertOffering(item))
	}
	return result, nil
}

func (e *Embedded) TestModel(ctx context.Context, providerRef, kind string, confirmCost bool) (questions.ForkTestResult, error) {
	res, err := e.engine.TestModel(ctx, providerRef, kind, confirmCost)
	if err != nil {
		return questions.ForkTestResult{}, mapError(err)
	}
	return questions.ForkTestResult{
		Kind:       res.Kind,
		Status:     res.Status,
		Reachable:  res.Reachable,
		Functional: res.Functional,
		LatencyMS:  res.LatencyMS,
		ErrorCode:  res.ErrorCode,
	}, nil
}

func (e *Embedded) InvalidateCache(ctx context.Context, entryID, reason string) (bool, error) {
	id, invalidated, err := e.store.InvalidateCache(ctx, entryID, "", reason, "main-platform")
	if err != nil {
		return false, &questions.ForkError{Code: "internal_error", Message: "无法失效缓存", Status: 500, Retryable: false}
	}
	if invalidated && id != entryID {
		return false, &questions.ForkError{Code: "service_unavailable", Message: "题库缓存失效结果不匹配", Status: 502, Retryable: false}
	}
	return invalidated, nil
}

func (e *Embedded) RequestStatus(ctx context.Context, idempotencyKey string) (questions.ForkRequestStatus, error) {
	status, err := e.engine.RequestStatus(ctx, idempotencyKey)
	if err != nil {
		return questions.ForkRequestStatus{}, mapError(err)
	}
	out := questions.ForkRequestStatus{
		State:     status.State,
		ErrorCode: status.ErrorCode,
		CreatedAt: status.CreatedAt,
	}
	if status.Response != nil {
		converted := convertResponse(status.Response)
		out.Response = &converted
	}
	return out, nil
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	te := tiku.AsError(err)
	return &questions.ForkError{
		Code:      te.Code,
		Message:   te.Message,
		Status:    te.HTTPStatus,
		Retryable: te.Retryable,
	}
}

func convertResponse(resp *tiku.Response) questions.ForkAnswerResponse {
	if resp == nil {
		return questions.ForkAnswerResponse{}
	}
	calls := make([]questions.Call, 0, len(resp.Usage.Calls))
	for _, call := range resp.Usage.Calls {
		calls = append(calls, questions.Call{
			Slot:             call.Slot,
			InputTokens:      call.InputTokens,
			OutputTokens:     call.OutputTokens,
			TotalTokens:      call.TotalTokens,
			CacheReadTokens:  call.CacheReadTokens,
			CacheWriteTokens: call.CacheWriteTokens,
			Status:           call.Status,
		})
	}
	return questions.ForkAnswerResponse{
		RequestID: resp.RequestID,
		Status:    resp.Status,
		Question:  resp.Question,
		Answer:    resp.Answer,
		Model: questions.ForkModel{
			OfferingID:   resp.Model.OfferingID,
			DisplayName:  resp.Model.DisplayName,
			Capabilities: append([]string(nil), resp.Model.Capabilities...),
		},
		Mode: resp.Mode,
		Cache: questions.ForkCache{
			Hit:       resp.Cache.Hit,
			EntryID:   resp.Cache.EntryID,
			CreatedAt: resp.Cache.CreatedAt,
		},
		Usage: questions.Usage{
			InputTokens:      resp.Usage.InputTokens,
			OutputTokens:     resp.Usage.OutputTokens,
			TotalTokens:      resp.Usage.TotalTokens,
			CacheReadTokens:  resp.Usage.CacheReadTokens,
			CacheWriteTokens: resp.Usage.CacheWriteTokens,
			Complete:         resp.Usage.Complete,
			Calls:            calls,
		},
		LatencyMS: resp.LatencyMS,
	}
}

func convertOffering(item tikucatalog.Offering) questions.ForkOffering {
	out := questions.ForkOffering{
		ID:              item.ID,
		PublicID:        item.PublicID,
		DisplayName:     item.DisplayName,
		Description:     item.Description,
		ProviderRef:     item.ProviderRef,
		Capabilities:    append([]string(nil), item.Capabilities...),
		MaxOutputTokens: item.MaxOutputTokens,
		PriceVersion:    item.PriceVersion,
		CachePolicy: questions.CachePolicy{
			Allow:   item.CachePolicy.Allow,
			Scope:   item.CachePolicy.Scope,
			TTLDays: item.CachePolicy.TTLDays,
		},
		Enabled:   item.Enabled,
		Default:   item.Default,
		SortOrder: item.SortOrder,
		Health:    item.Health,
		Version:   item.Version,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	}
	if item.Pricing != nil {
		pricing := &questions.OfferingPricing{
			Version:                      item.Pricing.Version,
			InputMicrosPerMillionTokens:  questions.Micros(item.Pricing.InputMicrosPerMillionTokens),
			OutputMicrosPerMillionTokens: questions.Micros(item.Pricing.OutputMicrosPerMillionTokens),
			MicrosPerMinor:               questions.Micros(item.Pricing.MicrosPerMinor),
			Rounding:                     item.Pricing.Rounding,
			Rule:                         item.Pricing.Rule,
		}
		if item.Pricing.CacheReadMicrosPerMillionTokens != nil {
			v := questions.Micros(*item.Pricing.CacheReadMicrosPerMillionTokens)
			pricing.CacheReadMicrosPerMillionTokens = &v
		}
		if item.Pricing.CacheWriteMicrosPerMillionTokens != nil {
			v := questions.Micros(*item.Pricing.CacheWriteMicrosPerMillionTokens)
			pricing.CacheWriteMicrosPerMillionTokens = &v
		}
		if item.Pricing.Reference != nil {
			pricing.Reference = &questions.PricingReference{
				Source:       item.Pricing.Reference.Source,
				SourceURL:    item.Pricing.Reference.SourceURL,
				Exchange:     item.Pricing.Reference.Exchange,
				ExchangeURL:  item.Pricing.Reference.ExchangeURL,
				ExchangeDate: item.Pricing.Reference.ExchangeDate,
				ExchangeRate: item.Pricing.Reference.ExchangeRate,
			}
		}
		out.Pricing = pricing
	}
	return out
}
