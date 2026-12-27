# Claude Code 接入 Nexus

在 [Claude Code 接入模板](client-integration.md#claude-code) 查看完整设置和验证命令。使用桌面版第三方网关时，参见 [Claude Desktop](client-integration.md#claude-desktop)。

1. 在 `/ui#models` 添加上游 API Key，在「路由」按需创建稳定别名。
2. 在 `/ui#connect` 为 Claude Code 签发命名密钥，选择获准的对话模型。保留 `/anthropic` 后缀，Claude Code 会追加 `/v1/messages`。
3. 把生成的 `env` 字段合并到个人的 `~/.claude/settings.json`，保留其他设置。`ANTHROPIC_AUTH_TOKEN` 使用客户端密钥。检查启动进程有没有继承旧地址或其他密钥。
4. 新开会话，运行模板的验证命令，按时间核对请求。工具调用、图像和多轮对话请按用途分别测试。

首次接入可以把 Haiku、Sonnet、Opus 和子代理指向同一个公开别名。后续拆分时检查每个别名的授权和已保存路由。`GET /anthropic/v1/models` 可查看这把密钥能发现的模型。
