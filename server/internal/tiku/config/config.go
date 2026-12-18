// Package config 读取内嵌题库运行与模型维护配置；
// 配置文件仅保存密钥文件路径，不保存密钥明文。
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	tiku "github.com/onprs/ByebyeOCS-Tiku"
)

const (
	DefaultMaxRequestBytes         = 32 << 20
	DefaultMaxImages               = tiku.DefaultMaxImages
	DefaultMaxImageBytes           = tiku.DefaultMaxImageBytes
	DefaultMaxImagePixels          = tiku.DefaultMaxImagePixels
	DefaultMaxAudios               = tiku.DefaultMaxAudios
	DefaultMaxAudioBytes           = tiku.DefaultMaxAudioBytes
	DefaultMaxOutputTokens         = tiku.DefaultMaxOutputTokens
	DefaultConcurrency             = tiku.DefaultConcurrency
	DefaultTimeout                 = tiku.DefaultTimeout
	DefaultCacheTTLDays            = tiku.DefaultCacheTTLDays
	DefaultMaxCacheTTLDays         = tiku.DefaultMaxCacheTTLDays
	DefaultPricingCatalogTTLHours  = 24
	DefaultPricingExchangeTTLHours = 24
	DefaultIdempotencyTTL          = 168 * time.Hour
)

var modelIDPattern = tiku.ModelIDPattern

type Limits struct {
	MaxRequestBytes int64 `json:"max_request_bytes"`
	MaxImages       int   `json:"max_images"`
	MaxImageBytes   int64 `json:"max_image_bytes"`
	MaxImagePixels  int64 `json:"max_image_pixels"`
	MaxAudios       int   `json:"max_audios,omitempty"`
	MaxAudioBytes   int64 `json:"max_audio_bytes,omitempty"`
	MaxOutputTokens int   `json:"max_output_tokens"`
	Concurrency     int   `json:"concurrency"`
	TimeoutSeconds  int   `json:"timeout_seconds"`
	// IdempotencyRetentionHours 是幂等响应载荷（答案）的保留期；幂等键、请求编号和
	// 摘要长期保留，过期结果返回结果不明，不会再次调用模型。
	IdempotencyRetentionHours int `json:"idempotency_retention_hours"`
}

type Cache struct {
	TTLDays       int  `json:"ttl_days"`
	MaxTTLDays    int  `json:"max_ttl_days"`
	SharedEnabled bool `json:"shared_enabled"`
}

type Provider struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Protocol   string `json:"protocol"`
	Vendor     string `json:"vendor,omitempty"`
	BaseURL    string `json:"base_url"`
	APIKeyFile string `json:"api_key_file,omitempty"`
}

type Model struct {
	ID              string `json:"id"`
	ProviderID      string `json:"provider_id,omitempty"`
	DisplayName     string `json:"display_name"`
	Protocol        string `json:"protocol,omitempty"`
	Vendor          string `json:"vendor,omitempty"`
	BaseURL         string `json:"base_url,omitempty"`
	Model           string `json:"model"`
	APIKeyFile      string `json:"api_key_file,omitempty"`
	Vision          bool   `json:"vision"`
	Audio           bool   `json:"audio"`
	ToolCall        bool   `json:"tool_call"`
	Reasoning       bool   `json:"reasoning"`
	Context         int    `json:"context"`
	Disabled        bool   `json:"disabled"`
	MaxOutputTokens int    `json:"max_output_tokens"`
}

type PanelUser struct {
	Username         string `json:"username"`
	PasswordHashFile string `json:"password_hash_file"`
	Role             string `json:"role"`
}

// PricingCache 控制模型参考价目录与汇率的本地缓存期限；缓存文件位于配置目录下的 cache/。
type PricingCache struct {
	CatalogTTLHours  int `json:"catalog_ttl_hours"`
	ExchangeTTLHours int `json:"exchange_ttl_hours"`
}

type Panel struct {
	Enabled bool        `json:"enabled"`
	Origin  string      `json:"origin"`
	Users   []PanelUser `json:"users"`
	// LocalAutoLogin 仅限回环入口的本地维护预览，免去每次重复登录；公开入口必须关闭。
	LocalAutoLogin bool `json:"local_auto_login,omitempty"`
}

type Config struct {
	// SourcePath 是实际读取的配置文件路径，仅供维护面板原子回写；不参与 JSON。
	SourcePath             string       `json:"-"`
	UpstreamCAFile         string       `json:"upstream_ca_file,omitempty"`
	DefaultModelID         string       `json:"default_model_id,omitempty"`
	CaptionModelID         string       `json:"caption_model_id,omitempty"`
	AudioModelID           string       `json:"audio_model_id,omitempty"`
	AllowLoopbackUpstreams bool         `json:"allow_loopback_upstreams,omitempty"`
	PromptVersion          string       `json:"prompt_version,omitempty"`
	NormalizationVersion   string       `json:"normalization_version,omitempty"`
	Limits                 Limits       `json:"limits"`
	Cache                  Cache        `json:"cache"`
	PricingCache           PricingCache `json:"pricing_cache"`
	Providers              []Provider   `json:"providers,omitempty"`
	Models                 []Model      `json:"models"`
	Panel                  Panel        `json:"panel"`
}

func applyDefaults(c *Config) {
	if c.Limits.MaxRequestBytes <= 0 {
		c.Limits.MaxRequestBytes = DefaultMaxRequestBytes
	}
	if c.Limits.MaxImages <= 0 {
		c.Limits.MaxImages = DefaultMaxImages
	}
	if c.Limits.MaxImageBytes <= 0 {
		c.Limits.MaxImageBytes = DefaultMaxImageBytes
	}
	if c.Limits.MaxImagePixels <= 0 {
		c.Limits.MaxImagePixels = DefaultMaxImagePixels
	}
	if c.Limits.MaxAudios <= 0 {
		c.Limits.MaxAudios = DefaultMaxAudios
	}
	if c.Limits.MaxAudioBytes <= 0 {
		c.Limits.MaxAudioBytes = DefaultMaxAudioBytes
	}
	if c.Limits.MaxOutputTokens <= 0 {
		c.Limits.MaxOutputTokens = DefaultMaxOutputTokens
	}
	if c.Limits.Concurrency <= 0 {
		c.Limits.Concurrency = DefaultConcurrency
	}
	if c.Limits.TimeoutSeconds <= 0 {
		c.Limits.TimeoutSeconds = int(DefaultTimeout / time.Second)
	}
	if c.Limits.IdempotencyRetentionHours <= 0 {
		c.Limits.IdempotencyRetentionHours = int(DefaultIdempotencyTTL / time.Hour)
	}
	if c.Cache.TTLDays <= 0 {
		c.Cache.TTLDays = DefaultCacheTTLDays
	}
	if c.Cache.MaxTTLDays <= 0 {
		c.Cache.MaxTTLDays = DefaultMaxCacheTTLDays
	}
	if c.PricingCache.CatalogTTLHours <= 0 {
		c.PricingCache.CatalogTTLHours = DefaultPricingCatalogTTLHours
	}
	if c.PricingCache.ExchangeTTLHours <= 0 {
		c.PricingCache.ExchangeTTLHours = DefaultPricingExchangeTTLHours
	}
	if c.PromptVersion == "" {
		c.PromptVersion = "fork-p1"
	}
	if c.NormalizationVersion == "" {
		c.NormalizationVersion = "fork-n1"
	}
	for i := range c.Models {
		if c.Models[i].Protocol == "" && c.Models[i].ProviderID == "" {
			c.Models[i].Protocol = tiku.ProtocolOpenAIChat
		}
	}
}

// Load 读取 JSON 配置并完成结构与安全约束校验。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("无法读取题库配置文件")
	}
	var c Config
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return nil, errors.New("题库配置文件 JSON 无效或包含未知字段")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, errors.New("题库配置文件路径无效")
	}
	c.SourcePath = absolute
	directory := filepath.Dir(absolute)
	if c.UpstreamCAFile != "" && !filepath.IsAbs(c.UpstreamCAFile) {
		c.UpstreamCAFile = filepath.Join(directory, c.UpstreamCAFile)
	}
	for index := range c.Providers {
		if value := c.Providers[index].APIKeyFile; value != "" && !filepath.IsAbs(value) {
			c.Providers[index].APIKeyFile = filepath.Join(directory, value)
		}
	}
	for index := range c.Models {
		if value := c.Models[index].APIKeyFile; value != "" && !filepath.IsAbs(value) {
			c.Models[index].APIKeyFile = filepath.Join(directory, value)
		}
	}
	for index := range c.Panel.Users {
		if value := c.Panel.Users[index].PasswordHashFile; value != "" && !filepath.IsAbs(value) {
			c.Panel.Users[index].PasswordHashFile = filepath.Join(directory, value)
		}
	}
	applyDefaults(&c)
	if err := c.Validate(); err != nil {
		return nil, err
	}
	c.resolveProviders()
	return &c, nil
}

func (c *Config) Validate() error {
	if c.Limits.MaxRequestBytes < 1024 || c.Limits.MaxRequestBytes > 32<<20 {
		return errors.New("max_request_bytes 必须在 1 KiB 到 32 MiB 之间")
	}
	if c.Limits.MaxImages < 1 || c.Limits.MaxImages > 32 {
		return errors.New("max_images 必须在 1 到 32 之间")
	}
	if c.Limits.MaxImageBytes < 1 || c.Limits.MaxImageBytes > 20<<20 {
		return errors.New("max_image_bytes 必须在 1 B 到 20 MiB 之间")
	}
	if c.Limits.MaxImagePixels < 1 || c.Limits.MaxImagePixels > 16000000 {
		return errors.New("max_image_pixels 必须在 1 到 16000000 之间")
	}
	if c.Limits.MaxAudios < 0 || c.Limits.MaxAudios > 8 {
		return errors.New("max_audios 必须在 1 到 8 之间；省略时使用默认值")
	}
	if c.Limits.MaxAudioBytes < 0 || c.Limits.MaxAudioBytes > 20<<20 {
		return errors.New("max_audio_bytes 必须在 1 B 到 20 MiB 之间；省略时使用默认值")
	}
	if c.Limits.MaxOutputTokens < 1 || c.Limits.MaxOutputTokens > 32768 {
		return errors.New("max_output_tokens 必须在 1 到 32768 之间")
	}
	if c.Limits.Concurrency < 1 || c.Limits.Concurrency > 16 {
		return errors.New("concurrency 必须在 1 到 16 之间")
	}
	if c.Limits.TimeoutSeconds < 5 || c.Limits.TimeoutSeconds > 900 {
		return errors.New("timeout_seconds 必须在 5 到 900 之间")
	}
	if c.Cache.TTLDays < 1 || c.Cache.TTLDays > c.Cache.MaxTTLDays || c.Cache.MaxTTLDays > 365 {
		return errors.New("cache.ttl_days 必须不高于 cache.max_ttl_days，且上限不超过 365 天")
	}
	if (c.PricingCache.CatalogTTLHours != 0 && (c.PricingCache.CatalogTTLHours < 1 || c.PricingCache.CatalogTTLHours > 720)) ||
		(c.PricingCache.ExchangeTTLHours != 0 && (c.PricingCache.ExchangeTTLHours < 1 || c.PricingCache.ExchangeTTLHours > 720)) {
		return errors.New("pricing_cache 缓存期限必须在 1 到 720 小时之间")
	}
	if c.Panel.Enabled {
		origin, err := url.Parse(c.Panel.Origin)
		if err != nil || origin.Hostname() == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || origin.Path != "" || (origin.Scheme != "http" && origin.Scheme != "https") {
			return errors.New("panel.origin 必须是无路径的完整来源地址")
		}
		if origin.Scheme == "http" {
			ip := net.ParseIP(origin.Hostname())
			if origin.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
				return errors.New("维护面板的非回环入口必须使用 HTTPS")
			}
		}
		if c.Panel.LocalAutoLogin {
			ip := net.ParseIP(origin.Hostname())
			if origin.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
				return errors.New("panel.local_auto_login 只能用于回环入口")
			}
		}
		if len(c.Panel.Users) < 1 || len(c.Panel.Users) > 16 {
			return errors.New("维护面板需要配置1到16个独立账号")
		}
		seenUsers := make(map[string]bool)
		maintainers := 0
		for _, user := range c.Panel.Users {
			if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`).MatchString(user.Username) || seenUsers[user.Username] || user.PasswordHashFile == "" {
				return errors.New("维护账号名称重复、无效或缺少密码哈希文件")
			}
			seenUsers[user.Username] = true
			if user.Role != "maintainer" && user.Role != "viewer" {
				return errors.New("维护账号角色必须为 maintainer 或 viewer")
			}
			if user.Role == "maintainer" {
				maintainers++
			}
		}
		if maintainers == 0 {
			return errors.New("维护面板至少需要一个维护员账号")
		}
	}
	providers := make(map[string]Provider, len(c.Providers))
	for _, provider := range c.Providers {
		if !modelIDPattern.MatchString(provider.ID) || providers[provider.ID].ID != "" {
			return errors.New("提供商标识无效或重复")
		}
		if strings.TrimSpace(provider.Name) == "" {
			return fmt.Errorf("提供商 %q 缺少名称", provider.ID)
		}
		if err := validateConnection(provider.Protocol, provider.BaseURL, provider.APIKeyFile, c.AllowLoopbackUpstreams); err != nil {
			return fmt.Errorf("提供商 %q: %w", provider.ID, err)
		}
		providers[provider.ID] = provider
	}
	seen := make(map[string]bool, len(c.Models))
	for i := range c.Models {
		m := c.Models[i]
		if m.ProviderID != "" {
			provider, ok := providers[m.ProviderID]
			if !ok {
				return fmt.Errorf("模型条目 %q 引用的提供商不存在", m.ID)
			}
			m.Protocol, m.BaseURL, m.APIKeyFile = provider.Protocol, provider.BaseURL, provider.APIKeyFile
		}
		if !modelIDPattern.MatchString(m.ID) {
			return fmt.Errorf("模型条目 %d 的 id 无效", i+1)
		}
		if seen[m.ID] {
			return fmt.Errorf("模型条目 id %q 重复", m.ID)
		}
		seen[m.ID] = true
		if strings.TrimSpace(m.DisplayName) == "" {
			return fmt.Errorf("模型条目 %q 缺少 display_name", m.ID)
		}
		if strings.TrimSpace(m.Model) == "" {
			return fmt.Errorf("模型条目 %q 缺少 model", m.ID)
		}
		if err := validateConnection(m.Protocol, m.BaseURL, m.APIKeyFile, c.AllowLoopbackUpstreams); err != nil {
			return fmt.Errorf("模型条目 %q: %w", m.ID, err)
		}
		if m.Context < 0 || m.Context > 10_000_000 {
			return fmt.Errorf("模型条目 %q 的 context 无效", m.ID)
		}
		if m.MaxOutputTokens < 0 || m.MaxOutputTokens > 32768 {
			return fmt.Errorf("模型条目 %q 的 max_output_tokens 无效", m.ID)
		}
	}
	if c.DefaultModelID != "" && !seen[c.DefaultModelID] {
		return errors.New("default_model_id 未在 models 中定义")
	}
	if c.CaptionModelID != "" && !seen[c.CaptionModelID] {
		return errors.New("caption_model_id 未在 models 中定义")
	}
	if c.AudioModelID != "" && !seen[c.AudioModelID] {
		return errors.New("audio_model_id 未在 models 中定义")
	}
	return nil
}

// ValidateProviderConnection 校验维护面板临时测试使用的连接，与持久配置采用相同约束。
func ValidateProviderConnection(protocol, baseURL string, hasKey, allowLoopback bool) error {
	keyFile := ""
	if hasKey {
		keyFile = "configured"
	}
	return validateConnection(protocol, baseURL, keyFile, allowLoopback)
}

func validateConnection(protocol, baseURL, keyFile string, allowLoopback bool) error {
	if err := tiku.ValidateConnection(protocol, baseURL, keyFile != "", allowLoopback); err != nil {
		if keyFile == "" && protocol != tiku.ProtocolOllamaChat {
			return errors.New("缺少 api_key_file")
		}
		return err
	}
	return nil
}

// resolveProviders 只填充运行时快照；持久化时模型仍只保存提供商引用。
func (c *Config) resolveProviders() {
	providers := make(map[string]Provider, len(c.Providers))
	for _, provider := range c.Providers {
		providers[provider.ID] = provider
	}
	for i := range c.Models {
		if provider, ok := providers[c.Models[i].ProviderID]; ok {
			c.Models[i].Protocol, c.Models[i].Vendor = provider.Protocol, provider.Vendor
			c.Models[i].BaseURL, c.Models[i].APIKeyFile = provider.BaseURL, provider.APIKeyFile
		}
	}
}

// LoadModelKeys 读取模型密钥文件；非 Ollama 模型必须有可用密钥。
func LoadModelKeys(items []Model) (map[string]string, error) {
	keys := make(map[string]string, len(items))
	// 同一提供商的模型可以共享密钥文件，避免重复读取。
	files := make(map[string]string)
	for _, model := range items {
		if model.APIKeyFile == "" {
			if model.Protocol != tiku.ProtocolOllamaChat {
				return nil, fmt.Errorf("模型条目 %q 缺少密钥文件", model.ID)
			}
			keys[model.ID] = ""
			continue
		}
		key, ok := files[model.APIKeyFile]
		if !ok {
			var err error
			key, err = ReadSecretFile(model.APIKeyFile)
			if err != nil {
				return nil, fmt.Errorf("模型条目 %q 的密钥文件不可用", model.ID)
			}
			files[model.APIKeyFile] = key
		}
		keys[model.ID] = key
	}
	return keys, nil
}

// ToRuntime 转换为 ByebyeOCS-Tiku 核心库运行时模型规格，不含密钥文件路径。
func (m Model) ToRuntime() tiku.Model {
	return tiku.Model{
		ID:              m.ID,
		DisplayName:     m.DisplayName,
		Protocol:        m.Protocol,
		Vendor:          m.Vendor,
		BaseURL:         m.BaseURL,
		Model:           m.Model,
		Vision:          m.Vision,
		Audio:           m.Audio,
		ToolCall:        m.ToolCall,
		Reasoning:       m.Reasoning,
		Context:         m.Context,
		Disabled:        m.Disabled,
		MaxOutputTokens: m.MaxOutputTokens,
	}
}

// ToRuntimeModels 批量转换为运行时模型规格切片。
func ToRuntimeModels(items []Model) []tiku.Model {
	result := make([]tiku.Model, len(items))
	for i := range items {
		result[i] = items[i].ToRuntime()
	}
	return result
}

// ReadSecretFile 读取密钥或服务令牌文件，限制长度并去除首尾空白。
func ReadSecretFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("无法读取密钥文件")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 4098))
	if err != nil {
		return "", errors.New("无法读取密钥文件")
	}
	if len(data) > 4097 {
		return "", errors.New("密钥文件内容过长")
	}
	value := strings.TrimSpace(string(data))
	if value == "" {
		return "", errors.New("密钥文件为空")
	}
	if len(value) > 4096 {
		return "", errors.New("密钥文件内容过长")
	}
	return value, nil
}

func (c *Config) Timeout() time.Duration {
	return time.Duration(c.Limits.TimeoutSeconds) * time.Second
}

func (c *Config) IdempotencyRetention() time.Duration {
	return time.Duration(c.Limits.IdempotencyRetentionHours) * time.Hour
}

func (c *Config) Model(id string) *Model {
	for i := range c.Models {
		if c.Models[i].ID == id {
			return &c.Models[i]
		}
	}
	return nil
}

func (c *Config) DefaultModel() *Model {
	if c.DefaultModelID == "" {
		return nil
	}
	return c.Model(c.DefaultModelID)
}

func (m *Model) EffectiveMaxOutputTokens(serverCap int) int {
	if m.MaxOutputTokens > 0 && m.MaxOutputTokens < serverCap {
		return m.MaxOutputTokens
	}
	return serverCap
}

// Capabilities 返回向主平台公开的能力名称。置信度不属于能力字段。
func (m *Model) Capabilities() []string {
	result := []string{"text"}
	if m.Vision {
		result = append(result, "vision")
	}
	if m.Audio {
		result = append(result, "audio")
	}
	if m.ToolCall {
		result = append(result, "tool_call")
	}
	return result
}

// Profile 返回共享核心使用的模型能力画像。
func (m *Model) Profile() tiku.Capability {
	return tiku.Capability{
		Vision: m.Vision, Audio: m.Audio, ToolCall: m.ToolCall, Reasoning: m.Reasoning, Context: m.Context,
		Matched: true, Method: "config", Entry: m.ID,
	}
}
