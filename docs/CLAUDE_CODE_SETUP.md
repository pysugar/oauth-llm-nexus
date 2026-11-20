# Claude Code + OAuth-LLM-Nexus 配置指南

Claude Code 可以使用 Nexus 的 Anthropic Messages 入口访问已注册的后端，包括使用官方 API Key 的 Gemini。

## 🚀 快速开始

### 1. 启动 Nexus 代理

```bash
# 使用 Homebrew
brew services start oauth-llm-nexus

# 或手动运行
./nexus
```

打开 `/ui`（发布版默认端口 8086，源码开发版默认 8080）。在后端页面启用目标 Provider 并配置上游密钥，在路由页面将别名 `team-chat` 绑定到它的实际对话模型。在接入页面创建用于 Claude Code 的客户端密钥。

### 2. 配置 Claude Code

在 `~/.claude/settings.json` 中添加以下配置：

```json
{
  "env": {
    "ANTHROPIC_AUTH_TOKEN": "sk-your-api-key-here",
    "ANTHROPIC_BASE_URL": "http://127.0.0.1:8086/anthropic",
    "ANTHROPIC_MODEL": "team-chat",
    "ANTHROPIC_DEFAULT_HAIKU_MODEL": "team-chat",
    "ANTHROPIC_DEFAULT_SONNET_MODEL": "team-chat",
    "ANTHROPIC_DEFAULT_OPUS_MODEL": "team-chat"
  },
  "model": "sonnet"
}
```

### 3. 验证效果

发起一次对话并在 Nexus 请求监控中检查实际后端。可先用同一把客户端密钥调用 `GET /anthropic/v1/models`，确认返回的模型中包含 `team-chat`。

## 📋 配置说明

| 环境变量 | 说明 |
|:---------|:-----|
| `ANTHROPIC_AUTH_TOKEN` | 从 Nexus Dashboard 获取的 API Key |
| `ANTHROPIC_BASE_URL` | Nexus 代理地址（默认 8086 端口） |
| `ANTHROPIC_MODEL` | 默认使用的模型 |
| `ANTHROPIC_DEFAULT_HAIKU_MODEL` | Claude 请求 haiku 时路由到的模型 |
| `ANTHROPIC_DEFAULT_SONNET_MODEL` | Claude 请求 sonnet 时路由到的模型 |
| `ANTHROPIC_DEFAULT_OPUS_MODEL` | Claude 请求 opus 时路由到的模型 |

## 🗺️ 模型路由

可以在路由页面将不同别名分别绑定到快速、推理或本地对话模型。`pinned` 固定首选后端，`failover` 按优先级使用已配置的可用后端。若模型未出现在列表中，请核对后端是否启用、上游 API Key 是否就绪，以及客户端密钥的模型与后端权限。
