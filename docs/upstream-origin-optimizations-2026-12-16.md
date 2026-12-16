# 上游 new-api-origin 精选优化规划与实施记录（2026-12-16）

## 背景与原则

- **基准日期**：2026-12-16（Asia/Shanghai）
- **参考仓库**：本地对照 `QuantumNous/new-api`（`new-api-origin` 基线 `65e80c796`）
- **本项目基线**：`new-api-plus` `main`（`991032f6`）
- **移植原则**：
  - 不直接覆盖或引入与本项目独立架构冲突的大重构（例如 `relaykit` / `pluginkit` 拆仓、插件市场、全局替换 `moego`）。
  - 所有改动必须完整兼容本项目已有的**线路系统**（`RouteSlot` / `RouteLine` / `ChannelRouteBinding` / 自动切线）、**阶梯表达式 / 按次 / 倍率计费**、**钱包与订阅 `BillingSession`** 以及 **SQLite / MySQL / PostgreSQL 三库兼容**。
  - 每项优化均按本项目代码风格实现，并补充确定性单元测试（`-race`、`go vet`、`go build ./...`）。

---

## 一、本轮优先实施清单（前 9 项）

| 编号 | 优化项 | 原生参考 Commit | 核心收益 | 与本项目适配要点 | 状态 |
| --- | --- | --- | --- | --- | --- |
| **01** | 流式写超时预算 `StreamWriteBudget` | `7e6596728` | 防止慢客户端/半开 TCP 挂死写 goroutine，同时不误杀大图/长代码流 | 封装在 `relay/helper/stream_scanner.go`，使用 `http.NewResponseController` 设置 `SetWriteDeadline`（30s 基础 + 8 KiB/s 预算），`service/http.go` 递归 `Unwrap` 保留 `FlushError()` | 已完成 |
| **02** | 上游 HTTP/2 连接健康检查（`SendPingTimeout` / `PingTimeout`） | `45746eee4` (#8059) | 及时探测并剔除闲置/静默断开的 HTTP/2 连接，减少长流中途断流 | 使用 Go 1.25 标准库 `http.HTTP2Config`，在 `common` 新增 `RELAY_HTTP2_PING_IDLE_TIMEOUT`（默认 0 关闭）与 `RELAY_HTTP2_PING_TIMEOUT`（默认 15s）并同步 `.env.example` | 已完成 |
| **03** | 准备与重试期间 SSE 流式保活 `keepAliveWriter` | `25372e30b` (#7857) | 渠道首包慢或切渠重试时避免前置 Nginx/CDN 超时踢断客户端 | 在 `relay/helper/common.go` 实现 `StartStreamKeepAlive` / `streamKeepAliveWriter`，在 `controller/relay.go` 与 `relay/channel/api_request.go` 接管保活并在进入 `StreamScannerHandler` 时平滑停止交棒 | 已完成 |
| **04** | 错误响应与存储诊断中的网络细节脱敏 | `2802c7a9e` | 避免把内网地址、端口、容器名（如 `127.0.0.1:8080`、`sub2-bridge`）暴露给客户端或用户可见日志 | 在 `common/network_error.go` 实现网络错误识别与脱敏，覆盖 `types/error.go`、`controller/relay.go`、`service/log_info_generate.go` 与 `model/log.go` 用户可见日志 | 已完成 |
| **05** | HTTP 200 非 SSE 异常体捕获 + 按渠道“空失败免扣费”开关 | `d05ada256` | 上游 200 返回纯 JSON 报错或 0 事件空流时可还原真实报错并按渠道开关免扣费 | 扩展 `StreamStatus` 暂存首事件前非 SSE 文本（上限 2 KiB），排除 `client_gone`/`ping_fail`；`ChannelSettings` 与前端渠道表单新增 `no_charge_empty_failure`，在全部流式入口统一执行 `WaiveEmptyStreamFailure` | 已完成 |
| **06** | 按首个非空输出记 TTFT 首字时间（`WithFirstResponsePredicate`） | `b69778632` (#8531) | 避免空角色帧或 `response.created` 提前冻结首字耗时，提升慢思考模型 TTFT 准确度 | 为 `StreamScannerHandler` / `ResponsesStreamScannerHandler` 增加 `WithFirstResponsePredicate`，OpenAI Chat / Responses / Chat-via-Responses 均按首个非空输出记录 TTFT | 已完成 |
| **07** | 防止单次请求触发的错误误禁渠道 | `1c63cc8c9` (#8345) | 区分请求自身内容/参数问题与渠道全局故障，避免单个坏请求 `AutoBan` 主力渠道 | 新增 `ParamOverrideRequestValueError`（请求值类型不匹配返 400 不重试不封渠）、修复图片转换失败补齐 `SkipRetry`，并在 `service/channel.go` 新增 `RelayErrorSource` 跳过 `local` 来源自动封渠 | 已完成 |
| **08** | Claude / Bedrock 流式重试与计费按“是否已交付输出”判定 | `080997bf2` (#8550)、`f895c2e77` | 未向客户端输出前允许切渠道重试；已输出后禁止重放并把上游错误帧透传给客户端 | 统一 `helper.StreamErrorData` 与 `claude.Stream`（`HandleData`/`Finish`），同步接入 `ClaudeStreamHandler` 与 Bedrock `awsStreamHandler`，并修正全缓存 prompt 零输入覆盖问题 | 已完成 |
| **09** | Responses WebSocket 转发支持 | `9fe0457ee` (#5062)、`26c488c44` (#8075)、`75f3d246e`、`801456a06` | 支持新版 Codex CLI `prefer_websockets` 直连 `/v1/responses` WS 模式，复用路由与用量结算 | 完整接入 `pkg/wsmanager`、`GET /v1/responses`、按渠道 `responses_websocket_enabled`（支持 OpenAI/Azure/Codex/AdvancedCustom 及前端开关）、线路选渠 `GetRouteLineSatisfiedChannel` + `TrackRouteSwitchAttempt`、统一 `BillingSession` 与 `ResponsesUsageAccumulator` | 已完成 |

---

## 二、后续分批规划清单（第 10～20 项）

| 编号 | 分类 | 优化项 | 原生参考 Commit | 核心收益 | 状态 |
| --- | --- | --- | --- | --- | --- |
| **10** | 安全鉴权 | 个人用量统计接口越权隔离 | `db1ea6e96` | 强制按当前登录用户 ID 过滤个人统计，防止越权查询 | 规划中 |
| **11** | 安全鉴权 | 已删除用户 API Key 返回 401 + Redis 鉴权缓存完整性校验 | `3a407cc9b` (#8381)、`706144769` (#8200) | 防止已删用户凭缓存放行或残缺缓存引发鉴权异常 | 规划中 |
| **12** | 安全鉴权 | 访问日志隐藏 URL 查询凭据 | `30748c655` (#7972) | 防止 `?key=` 等查询凭据明文写入 Gin 访问日志 | 规划中 |
| **13** | 安全鉴权 | 防账号邮箱枚举 | `1e7d0932f` | 收紧认证接口邮箱存在性提示，防扫库枚举 | 规划中 |
| **14** | 性能稳定 | 参数覆盖正则编译缓存 | `01da3a55f` (#8061) | 消除 `relay/common/override.go` 每次请求重复 `regexp.Compile` 的开销 | 规划中 |
| **15** | 性能稳定 | Redis 限流脚本 `NOSCRIPT` 自动恢复 + 取消中止返 499 | `e2a0c4b16` (#6486)、`5911c8cca` (#8512) | 防止 Redis flush/重启后限流持续失败与无效等待 | 规划中 |
| **16** | 渠道治理 | 手动禁用渠道不被请求失败覆盖 + 多 Key 重新启用自动恢复 | `ada15c050`、`433830b4e` | 保护管理员手动禁用状态，完善多 Key 渠道恢复闭环 | 规划中 |
| **17** | 日志与任务 | 日志轮转后 Gin 日志保持写入新文件 + 任务轮询走状态索引 | `4193734a2` (#8098)、`0d0d396f4` (#8529) | 防止轮转丢日志与大任务表全表扫描 | 规划中 |
| **18** | 路由调度 | 渠道亲和性回退从最高优先级开始 | `fcc241cdf` (#8078) | 粘性渠道失效后按最高优先级回退选渠（需兼容线路绑定优先级） | 规划中 |
| **19** | 可观测性 | 上游响应模型不一致标记 | `ed7c4e35d` (#7418) | 上游实际返回 `response.model` 与请求模型不符时在日志打标 | 规划中 |
| **20** | 计费通知 | 订阅超额结算封顶 + 低余额提醒按结算后余额触发 | `1c0b4d647` (#8523)、`464c58998` (#8537) | 避免高并发订阅超额报错丢单，提升低余额提醒准确性 | 规划中 |

---

## 三、明确暂不直接照搬的上游变更

- **`relaykit` / `pluginkit` 拆仓与插件市场体系**（#6369 / #8271）：改动范围极大，与本项目线路与计费扩展路径差异较大。
- **全面替换 `moego/moejs` JSON/正则底层**（#8148 / #8311）：依赖改动面广，按实际性能瓶颈再评估。
- **内置 `Sub2API` 渠道类型**（`2d23cdf29`）：本项目已通过现有渠道与线路定价稳定对接 `sub2api`，无需替换现有渠道体系。

---

## 四、实施记录

### 第一批（2026-12-16）：已完成 #01～#09

- **#01 流式写超时预算**：`relay/helper/stream_scanner.go`、`relay/helper/common.go`、`service/http.go`（多层 `Unwrap` 保持 `FlushError()`）、`relay/helper/stream_scanner_test.go`。
- **#02 HTTP/2 连接健康检查**：`common/constants.go`、`common/init.go`、`.env.example`、`service/http_client.go`、`service/http_client_test.go`（使用 Go 1.25 标准库 `http.HTTP2Config`，覆盖直连/HTTP 代理/SOCKS5 代理）。
- **#03 请求级 SSE 保活**：`relay/helper/common.go`、`relay/helper/stream_scanner.go`、`relay/channel/api_request.go`、`controller/relay.go`、`relay/helper/stream_scanner_test.go`。
- **#04 网络错误细节脱敏**：`common/network_error.go`、`common/network_error_test.go`、`types/error.go`、`controller/relay.go`、`service/log_info_generate.go`、`model/log.go`。
- **#05 HTTP 200 非 SSE 异常体捕获 + 空流失败免扣费**：`dto/channel_settings.go`、`relay/common/stream_status.go`、`relay/helper/stream_scanner.go`、`relay/request_billing.go`、`relay/request_billing_test.go`、`relay/{claude,compatible,gemini,responses}_handler.go`、`relay/chat_completions_via_responses.go`、`service/log_info_generate.go`、`i18n/{keys.go,i18n.go,locales/*}` 及前端渠道开关。
- **#06 非空首字 TTFT**：`relay/common/relay_info.go`、`relay/helper/stream_scanner.go`、`relay/channel/openai/{helper.go,relay-openai.go,relay_responses.go,chat_via_responses.go,stream_first_response_test.go}`。
- **#07 防请求错误误封渠道**：`relay/common/override.go`、`relay/param_override_error.go`、`relay/param_override_error_test.go`、`relay/image_handler.go`、`service/channel.go`、`service/channel_test.go`。
- **#08 Claude / Bedrock 流式重试与按交付输出计费**：`dto/claude.go`、`relay/helper/common.go`、`controller/relay.go`、`relay/channel/claude/{relay-claude.go,relay_stream_test.go}`、`relay/channel/aws/relay-aws.go`。
- **#09 Responses WebSocket 转发支持**：`pkg/wsmanager/{wsmanager.go,wsmanager_test.go}`、`service/{ws_close.go,responses_usage.go,responses_usage_test.go,channel.go,channel_select.go,route_line_select.go,route_switch_rule.go}`、`model/{channel_satisfy.go,channel_cache.go,ability.go}`、`middleware/{auth.go,auth_ws_test.go}`、`relay/channel/api_request.go`、`relay/{responses_request.go,responses_handler.go,responses_websocket.go,responses_websocket_test.go,websocket.go}`、`controller/{responses_websocket.go,channel.go}`、`router/relay-router.go`、`main.go`，以及 `web/default/` 渠道开关与 6 语言 i18n（`en`/`zh`/`fr`/`ja`/`ru`/`vi`）。
