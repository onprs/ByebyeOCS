package tikuadapter

import (
	"testing"
	"time"

	tiku "github.com/onprs/ByebyeOCS-Tiku"
	"github.com/onprs/ByebyeOCS/server/internal/questions"
	tikucatalog "github.com/onprs/ByebyeOCS/server/internal/tiku/catalog"
)

func TestConvertOfferingAndResponsePreserveAllFields(t *testing.T) {
	read := tikucatalog.Micros(2500)
	write := tikucatalog.Micros(3500)
	now := time.Now().UTC().Truncate(time.Second)
	src := tikucatalog.Offering{
		ID: "00000000-0000-4000-8000-000000000001", PublicID: "qm_0123456789abcdef0123456789abcdef",
		DisplayName: "标准模型", Description: "说明", ProviderRef: "primary",
		Capabilities: []string{"text", "vision"}, MaxOutputTokens: 2048, PriceVersion: "v1",
		Pricing: &tikucatalog.Pricing{
			Version: "v1", InputMicrosPerMillionTokens: 10000, OutputMicrosPerMillionTokens: 20000,
			CacheReadMicrosPerMillionTokens: &read, CacheWriteMicrosPerMillionTokens: &write,
			Reference: &tikucatalog.PricingReference{
				Source: "models.dev", SourceURL: "https://models.dev/api.json",
				Exchange: "Frankfurter", ExchangeURL: "https://api.frankfurter.dev/v2/rate/usd/cny",
				ExchangeDate: "2026-10-01", ExchangeRate: "7.12",
			},
			MicrosPerMinor: 10000, Rounding: "ceil", Rule: "token-v1",
		},
		CachePolicy: tikucatalog.CachePolicy{Allow: true, Scope: "user", TTLDays: 7},
		Enabled:     true, Default: true, SortOrder: 1, Health: "configured", Version: 2, CreatedAt: now, UpdatedAt: now,
	}
	got := convertOffering(src)
	if got.PublicID != src.PublicID || got.MaxOutputTokens != 2048 || got.Pricing == nil ||
		got.Pricing.CacheReadMicrosPerMillionTokens == nil || *got.Pricing.CacheReadMicrosPerMillionTokens != 2500 ||
		got.Pricing.Reference == nil || got.Pricing.Reference.ExchangeRate != "7.12" {
		t.Fatalf("公开条目转换丢失字段: %+v", got)
	}

	in, out, total := int64(10), int64(5), int64(15)
	entryID := "entry-1"
	resp := convertResponse(&tiku.Response{
		RequestID: "req-1", Status: "answered", Question: "题", Answer: "WHO",
		Model: tiku.ModelInfo{OfferingID: "primary", DisplayName: "标准模型", Capabilities: []string{"text"}},
		Mode:  "cache_first", Cache: tiku.CacheInfo{Hit: false, EntryID: &entryID, CreatedAt: &now},
		Usage: tiku.Usage{
			InputTokens: &in, OutputTokens: &out, TotalTokens: &total, Complete: true,
			Calls: []tiku.Call{{Slot: "answer", InputTokens: &in, OutputTokens: &out, TotalTokens: &total, Status: "ok"}},
		},
		LatencyMS: 42,
	})
	if resp.Answer != "WHO" || len(resp.Usage.Calls) != 1 || *resp.Usage.TotalTokens != 15 {
		t.Fatalf("作答响应转换异常: %+v", resp)
	}

	mapped := mapError(tiku.NewError("model_disabled", "已停用", 409, false))
	fe, ok := mapped.(*questions.ForkError)
	if !ok || fe.Code != "model_disabled" || fe.Status != 409 || fe.Retryable {
		t.Fatalf("错误映射异常: %#v", mapped)
	}
}
