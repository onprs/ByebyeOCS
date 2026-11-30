package questions

import (
	"encoding/base64"
	"testing"
)

func TestValidateAudiosAndEstimateWithMedia(t *testing.T) {
	mp3 := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x10"), make([]byte, 24)...)
	dataURL := "data:audio/mpeg;base64," + base64.StdEncoding.EncodeToString(mp3)

	count, digest, err := validateAudios("【听力题】[音频1] 请选择正确答案", "A. X\nB. Y", []string{dataURL}, 4, 1<<20)
	if err != nil || count != 1 || digest == "" {
		t.Fatalf("合法内联音频校验失败: count=%d digest=%q err=%v", count, digest, err)
	}
	if _, _, err := validateAudios("[音频2] 越界占位", "", []string{dataURL}, 4, 1<<20); err == nil {
		t.Fatal("越界 [音频2] 标记应被拒绝")
	}
	badDataURL := "data:audio/mpeg;base64," + base64.StdEncoding.EncodeToString([]byte("not-an-audio-stream-header"))
	if _, _, err := validateAudios("听力题", "", []string{badDataURL}, 4, 1<<20); err == nil {
		t.Fatal("非音频魔数数据应被拒绝")
	}

	svc := &Service{
		maxInput:         1000,
		imageInput:       500,
		captionOutput:    200,
		audioInput:       4000,
		transcribeOutput: 1500,
	}
	offering := &Offering{
		Pricing: &OfferingPricing{
			Version:                      "v1",
			InputMicrosPerMillionTokens:  1_000_000,
			OutputMicrosPerMillionTokens: 2_000_000,
			MicrosPerMinor:               10000,
			Rounding:                     "ceil",
			Rule:                         "tokens_x_micros_per_million_v1",
		},
	}
	plainQuote, err := svc.estimateQuoteWithMedia(offering, 1000, 0, 0)
	if err != nil {
		t.Fatalf("无音频预估报价失败: %v", err)
	}
	audioQuote, err := svc.estimateQuoteWithMedia(offering, 1000, 0, 1)
	if err != nil {
		t.Fatalf("含音频预估报价失败: %v", err)
	}
	if audioQuote.InputTokens != plainQuote.InputTokens+4000 || audioQuote.OutputTokens != plainQuote.OutputTokens+1500 {
		t.Fatalf("音频输入/转写输出 token 未纳入预占上界: plain=%+v audio=%+v", plainQuote, audioQuote)
	}

	in1, out1, tot1 := int64(3200), int64(300), int64(3500)
	in2, out2, tot2 := int64(600), int64(20), int64(620)
	inSum, outSum, totSum := in1+in2, out1+out2, tot1+tot2
	resp := ForkAnswerResponse{
		RequestID: "qq_test01",
		Status:    "answered",
		Answer:    "B",
		Mode:      "cache_first",
		Model:     ForkModel{OfferingID: "model-1"},
		Usage: Usage{
			InputTokens:  &inSum,
			OutputTokens: &outSum,
			TotalTokens:  &totSum,
			Complete:     true,
			Calls: []Call{
				{Slot: "transcribe", InputTokens: &in1, OutputTokens: &out1, TotalTokens: &tot1, Status: "ok"},
				{Slot: "answer", InputTokens: &in2, OutputTokens: &out2, TotalTokens: &tot2, Status: "ok"},
			},
		},
	}
	if err := normalizeForkResponse(&resp, "qq_test01", "model-1", "cache_first", 8+4+1); err != nil || resp.Status != "answered" || !resp.Usage.Complete {
		t.Fatalf("transcribe+answer 双调用完整用量应通过校验: status=%s complete=%v err=%v", resp.Status, resp.Usage.Complete, err)
	}
}
