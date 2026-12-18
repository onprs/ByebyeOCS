# 内嵌题库适配与集成联调规范

> **适用范围**：开发维护环境，说明主服务（`server/`）与独立纯 Go 题库核心库（`github.com/onprs/ByebyeOCS-Tiku`）之间的适配契约、公开条目唯一绑定、完整选项保留及内嵌集成验证方法。

## 1. 公开目录唯一绑定与价格快照收敛

在完成 [决策 0011](../decisions/0011-tiku-panel-catalogue.md) 收敛并将核心库拆分为 `github.com/onprs/ByebyeOCS-Tiku` 后，模型与目录数据的所有权边界如下：

1. **一对一绑定与软删除释放（主库迁移 36 `tiku` schema）**：在 `tiku.offerings` 中，每个上游配置模型在同一时刻最多只能绑定一个未删除的公开条目（重复发布或改绑至已占用模型会被数据库约束与业务层双重拒绝）。维护员删除公开条目时执行软删除，立即释放该上游模型的绑定槽位，同时完整保留历史 `offering_price_versions` 与既有查询账务引用。
2. **主平台目录镜像同步（主库迁移 24）**：主平台定期及按需通过进程内适配器 `adapters/tiku.ListOfferings` 更新 `public.question_offerings` 只读镜像；主平台自身不提供任何创建/修改模型或题库价格的接口。
3. **查询级冻结不可变快照**：主平台发起查题前，将目标条目的 UUID、`provider_ref`、当前价格版本与四项微元费率（普通输入、输出、缓存读取、缓存创建）、有效输出预算 `max_output_tokens` 及请求级 `cache_policy` 冻结写入 `question_queries`。即使题库面板随后调价或下架条目，已在途查询的幂等重放与最终结算仍严格依据首次冻结快照执行。

## 2. 选项全文保留与精确缓存兼容

- **防止英文与布尔答案截断**：针对选项内容本身为英文缩写或单词（如 `HTTP`、`WHO`、`true`）的单选题与判断题，核心库解析器完整保留 `<answer>` 标签内的选项全文。
- **规范化版本隔离（`/choice-text-v2`）**：精确缓存键自动附加 `/choice-text-v2` 规范化后缀，并纳入作答模型与辅助转述/转写模型的端点、密钥指纹及有效输出预算，确保旧版或不同连接配置的缓存不会污染新查询；仅修改模型展示名称不会导致已有精确缓存失效。

## 3. 内嵌集成联调与面板回归

在配置好隔离测试 PostgreSQL 连接文件 `BYEBYEOCS_TEST_DATABASE_DSN_FILE`（测试角色需具备 `CREATEDB` 权限）后，可在仓库根目录执行全链路集成测试：

```bash
# 1. 静态检查与单库集成测试（含内嵌题库与 /panel/ 联调）
go -C server vet -tags=integration ./...
BYEBYEOCS_TEST_DATABASE_DSN_FILE="$PWD/.local/test.dsn" \
  go -C server test -race -count=1 -p 2 -tags=integration ./...

# 2. 单独运行内嵌题库端到端联调测试
BYEBYEOCS_TEST_DATABASE_DSN_FILE="$PWD/.local/test.dsn" \
  go -C server test -race -count=1 -tags=integration ./internal/app -run '^TestEmbeddedTiku' -v
```

该联调测试会在进程内真实挂载内嵌 `ByebyeOCS-Tiku` 核心与 `/panel/` 面板到主服务 HTTP 实例，完整验证面板独立登录、CSRF/Origin 防护、只读角色拦截、提供商与上游模型热保存、公开条目发布、五类题型自动交卷、交卷回执丢失后只读复核、错误缓存报告失效及复式账本微元结算。
