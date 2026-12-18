# 测验题面字形维护辅助工具（开发维护环境）

> **适用范围**：开发维护环境。公开部署与生产运行**不需要**使用本目录脚本；正式 Go 服务通过独立依赖包 `github.com/onprs/ByebyeOCS-Chaoxing` 内置原版字体几何轮廓参考库（`secretfont_reference.bin.gz`），可在无外部字体、无 Python、无浏览器的环境下直接还原学习通动态混淆题面。

## 工具分工

- **本目录（ByebyeOCS 维护环境）**：仅保留 `fetch_pages.py`，用于从本地维护数据库读取待采样测验章节并抓取未作答测验页面样本到 `.local/probe/pages/`（需仓库根私密 `.env` 授权）。
- **独立包仓库（`ByebyeOCS-Chaoxing`）**：离线字形打标脚本（`scripts/secretfont/label_pages*.py`）、参考库重建工具（`tools/secretfont-reference`）、签名索引生成与核查工具（`tools/secretfont-index`、`tools/secretfont-audit`、`tools/check-signatures`）均已随超星协议包迁至独立仓库维护。

## 采样命令（维护环境）

```bash
python3 -m venv .local/probe/venv
.local/probe/venv/bin/python scripts/secretfont/fetch_pages.py
```

采集后的页面样本可在 `ByebyeOCS-Chaoxing` 仓库中按其 `scripts/secretfont/README.md` 与 [docs/development/secretfont-index.md](../../docs/development/secretfont-index.md) 说明完成离线核查与索引更新。
