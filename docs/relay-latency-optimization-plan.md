# Relay 请求全链路性能优化方案

> 基于当前代码库从 HTTP 请求进入、鉴权、限流、选渠、计价、预扣费、上游转发、流式/非流式响应处理到后置结算与日志落库的完整链路分析整理。
>
> 优化空间明确分为两类：
> - **A 类（毫秒级，网关自身代码与并发瓶颈）**：常规场景省 **20 ~ 240ms**，长上下文额外省 **30 ~ 165ms**，主要价值在于降低 TTFB 网关开销、消除 DB 行锁与连接池排队、提升高并发 QPS 上限。
> - **B 类（秒级，路由粘性、连接容错与上游交互策略）**：直接改善用户体感与「性能健康」看板中的 TTFT / 端到端长尾，单次请求可省 **1 ~ 30 秒+**。

---

## 一、总体预期收益汇总

| 维度 | 典型场景 | 当前预估耗时 | 优化后目标 | 预计收益 |
| :--- | :--- | :--- | :--- | :--- |
| **网关自身（A 类）** | 常规短文本（同机房 MySQL + Redis，默认配置） | 25 ~ 65 ms | 2 ~ 6 ms | **-20 ~ 60 ms（-80%~90%）** |
| **网关自身（A 类）** | 云 RDS（2~5ms RTT）/ 开启限流或订阅 / 中高并发 | 60 ~ 250+ ms | 3 ~ 10 ms | **-55 ~ 240+ ms（-90%+）** |
| **网关自身（A 类）** | 长上下文（50k~100k tokens，如编码 Agent） | 额外 +35 ~ 185 ms | +3 ~ 15 ms | **额外 -30 ~ 165 ms** |
| **网关自身（A 类）** | OpenAI 流式 1-chunk 扣留缓冲（TTFT） | 额外 +15 ~ 50 ms | 0 ms | **-15 ~ 50 ms** |
| **端到端体感（B 类）** | 多渠道线路下长上下文 Prompt Cache 失效 | 首字 +3 ~ 12 s | 粘性命中 Cache | **-3 ~ 12 s** |
| **端到端体感（B 类）** | 多渠道存在慢渠道/限流排队但未报错 | 额外 +1 ~ 15 s | 动态降权/避让 | **-1 ~ 15 s** |
| **端到端体感（B 类）** | 跨国链路死连接 / 上游无首包响应 | 卡死 10 ~ 300 s | 快速失败切换 | **长尾降至 2 ~ 5 s** |
| **端到端体感（B 类）** | 多图外链串行重复下载转 Base64 | 额外 +1 ~ 10+ s | 并发+跨请求缓存 | **-1 ~ 10+ s** |

---

## 二、当前完整请求链路耗时地图

```text
客户端 HTTP 请求
  ├─ [中间件] DecompressRequestMiddleware / Stats / SystemPerformanceCheck
  ├─ [中间件] TokenAuth                    -> Redis HGETALL token + user (2 RTT)
  ├─ [中间件] ModelRequestRateLimit        -> Redis LLen/LIndex/Expire + EvalSha (3~4 RTT)
  ├─ [中间件] Distribute
  │    ├─ getModelFromJSONBody             -> 读全量 Body + gjson.ValidBytes 全扫描
  │    ├─ GetRouteLineSatisfiedChannel     -> 同步 7~8 条 SQL（完全无缓存，绕过内存 channelsIDM）
  │    └─ [问题] 命中线路后直接跳过 ChannelAffinity（多渠道线路破坏 Prompt Cache 粘性）
  │    └─ 记录 StartTime (TTFT & 平均延迟计时起点)
  ├─ [Controller] Relay
  │    ├─ beginRelayTracking               -> 若带 Client-Request-Id，1 次 Redis Lua
  │    ├─ GetAndValidateRequest            -> encoding/json 全量反序列化
  │    ├─ GetTokenCountMeta + Estimate     -> 拼大字符串 + tiktoken BPE 分词 / 同步下载外链图片
  │    ├─ ModelPriceHelper                 -> 再次同步 3~4 条 SQL（重复查 RouteLine / ModelPrice / UserRouteRatio）
  │    ├─ PreConsumeBilling                -> 查 HasActiveUserSubscription (SQL) + 重复查 Redis + 2 条 UPDATE SQL（或订阅 FOR UPDATE 事务）
  │    └─ TrackRouteSwitchAttempt          -> Redis Eval(原文脚本) / 触发时同步 DB 事务
  ├─ [Relay Handler] Text / Claude / Responses
  │    ├─ common.DeepCopy                  -> jinzhu/copier 纯反射递归深拷贝
  │    ├─ Convert + Marshal + Override     -> encoding/json 序列化 + RemoveDisabledFields + sjson 拷贝
  │    ├─ DoRequest                        -> 上游 HTTP（无 ResponseHeaderTimeout / 默认无 H2 Ping）
  │    ├─ DoResponse                       -> OpenAI 流式 1-chunk 扣留 + 每帧 Unmarshal + SetWriteDeadline
  │    └─ PostTextConsumeQuota (同步阻塞!) -> 3~4 条 UPDATE SQL（含 channels 热门行锁）+ 重复查 UserSetting + 同步 INSERT logs + 同步写文件日志
  └─ [中间件收尾] RecordChannelAffinity + recordRedisRequest (3 次串行 Redis) + BodyStorageCleanup
```

---

## 三、A 类优化方案：网关自身效率与高并发抗压（毫秒级）

### P0：零代码改配置（立即可做，预计省 15 ~ 100+ ms）

1. **开启批量配额更新：`BATCH_UPDATE_ENABLED=true`**
   - **现状**：`common/constants.go:175` 默认 `false`，每次请求同步执行多条 `UPDATE users`、`UPDATE tokens`、`UPDATE channels`，高并发下热门渠道行锁严重争用。
   - **效果**：合并为定时批量更新，立即省掉单请求 3~5 次同步写 SQL。
   - **注意**：需评估进程异常崩溃时最多丢失一个 `BATCH_UPDATE_INTERVAL`（默认 5 秒）窗口内的额度变更统计（可结合优雅停机 flush 兜底）。

2. **调大 Redis 连接池：`REDIS_POOL_SIZE=100`（按并发调整至 100~200）**
   - **现状**：`common/redis.go:39` 默认仅 `10`。单请求涉及鉴权、限流、配额缓存、亲和、切线计数等多处 Redis 访问，高并发下极易因池满排队增加 20~100ms+。

3. **调大单 Host 空闲连接数：`RELAY_MAX_IDLE_CONNS_PER_HOST=300`、`RELAY_MAX_IDLE_CONNS=1000`**
   - **现状**：`common/init.go:118-119` 默认单 Host 上限 `100`。若流量集中在少数上游域名，超出部分会频繁新建连接，单次 TCP+TLS 握手额外耗时 50~250ms。

4. **按需关闭预扣前精确分词与外链媒体下载：`CountToken=false`、`GET_MEDIA_TOKEN=false`**
   - **现状**：`common/init.go:150-151` 两者默认均为 `true`。
   - **效果**：若主要依赖上游返回的 `usage` 结算（已开启 `FORCE_STREAM_OPTION=true`），关闭后可省掉长上下文同步 BPE 分词（20~120ms）与外链图片预下载（200~3000ms）。
   - **注意**：若存在低余额用户防超扣需求，建议保留轻量字节估算（见 P2-3），而非直接关闭校验。

---

### P1：高收益低风险代码改造（核心消灭同步 DB 阻塞，预计省 20 ~ 200+ ms）

#### P1-1：线路路由 + 用户线路倍率 + 切线状态全链路缓存与上下文透传
- **涉及文件**：
  - `model/route_line.go`（`ListEffectiveRouteLineSelections`、`ListEnabledRouteLineBindings`、`GetEnabledRouteLineModelPrice`）
  - `model/user_route_ratio.go`（`ResolveUserRouteLineFactor`）
  - `model/route_switch_rule.go`（`GetActiveRouteSwitchOverride`、`ListActiveRouteSwitchLocks`）
  - `service/route_line_select.go`、`relay/helper/price.go`（`resolveRouteLineBillingConfig`）
  - `model/token_cache.go`
- **当前问题**：
  - 每次请求同步执行 **10~12 条 SQL**，其中 `RouteLine` 和 `ModelPrices` 在选渠和计价阶段被各查一次；
  - `ListEnabledRouteLineBindings` 通过 `Preload("Channel")` 直接回库拉取渠道全字段，未复用内存缓存 `channelsIDM`；
  - `ListEffectiveRouteLineSelections` 单独回库查 `tokens.route_locked` 等 3 个字段。
- **改造方案**：
  1. **静态/低频配置进内存快照**（与 `InitChannelCache` 同周期刷新 + 写接口主动触发刷新/Redis PubSub 广播多节点失效）：
     - `RouteSlot` 全量列表；
     - `RouteLine` + `RouteLineModelPrice` 索引表（`lineId -> modelName -> price`）；
     - `ChannelRouteBinding` 列表（仅存 `channel_id` 与优先级/权重，运行时直接从 `channelsIDM` 取 `*Channel`）。
  2. **Token 级/用户级配置走短 TTL HybridCache（本地 LRU + Redis）并在写操作时主动失效**：
     - `Token` 现有 Redis Hash 补存 `RouteLocked / LockedRouteSlotId / LockedRouteLineId`；
     - `ApiKeyRouteOverride` 按 `tokenId` 缓存（空结果也缓存，防穿透）；
     - `UserRouteRatio` 按 `userId` 缓存（空结果也缓存）；
     - `RouteSwitchOverride` 按 `tokenId:slotId` 缓存。
  3. **选渠结果透传到 Context**：
     - `GetRouteLineSatisfiedChannel` 将命中的 `EffectiveRouteLineSelection` 直接存入 `gin.Context`，`resolveRouteLineBillingConfig` 直接读取，彻底消灭计价阶段的重复查库。
  4. **自动切线计数优化**：
     - `service/route_switch_counter.go` 改用 `redis.NewScript`（使用 `EvalSha` 避免每次传脚本全文）；
     - 将 `TrackRouteSwitchAttempt` 异步化（通过 `gopool.Go` 投递，不阻塞当前请求发往上游）。
- **预期收益**：线路路由 + 计价从 **8~60ms** 降至 **< 0.5ms**。

#### P1-2：订阅存在性缓存 & 请求内缓存复用
- **涉及文件**：`service/billing_session.go`、`model/subscription.go`、`service/quota.go`、`model/user_cache.go`
- **当前问题**：
  - 默认 `subscription_first` 导致**所有非订阅用户**每次请求都同步查一次 `SELECT COUNT(*) FROM user_subscriptions ...`（`HasActiveUserSubscription`）；
  - `GetUserQuota`、`PreConsumeTokenQuota`、`RecordConsumeLog` 重复查询 `TokenAuth` 刚刚已拉取的 Redis Hash。
- **改造方案**：
  1. 给 `HasActiveUserSubscription(userId)` 增加本地/Redis 短 TTL 缓存（或写入 `UserBase` Hash），在订阅开通/续费/过期/取消时主动失效；
  2. `TokenAuth` 查到的 `token` 和 `userCache` 完整对象存入 `gin.Context`，后续预扣、计价、`RecordConsumeLog`（如 `RecordIpLog`）直接复用，不再重复 `HGETALL`；
  3. 订阅用户高并发场景下，后续可评估将预扣改为 Redis Lua 原子预扣 + 异步落库，消除 `user_subscriptions` 行锁排队。
- **预期收益**：钱包路径省 **3 ~ 30ms**，减少 2~3 次冗余 Redis RTT。

#### P1-3：后置结算与消费日志异步批量化
- **涉及文件**：`service/text_quota.go`（`PostTextConsumeQuota`）、`model/log.go`（`RecordConsumeLog`、`createLog`）、`logger/logger.go`
- **当前问题**：
  - `PostTextConsumeQuota` 同步执行配额更新、结算和 `LOG_DB.Create(log)`（写含 10+ 索引的 `logs` 表），阻塞 HTTP 响应真正结束（且拉高 `perf_metrics` 记录的端到端延迟）；
  - `logger.LogInfo` 同步持有读锁写 stdout + 磁盘文件，且 `RecordConsumeLog` 同步做 `GetJsonString(params)`。
- **改造方案**：
  1. **日志异步批量写入器**：引入有界 Channel + 后台批量 Worker（如满 100 条或每 200ms 执行一次 `CreateInBatches`，支持优雅停机信号 `SIGTERM` 时 drain 落盘；队列满时降级同步写，不丢计费日志）；
  2. **非阻塞后置统计**：`UpdateUserUsedQuotaAndRequestCount`、`UpdateChannelUsedQuota`、通知发送、`RecordChannelAffinity` 全部脱离请求主路径；
  3. **文件日志缓冲**：`logger/logger.go` 改为异步 channel + `bufio.Writer` 定时 flush，避免每条请求同步磁盘 syscall。
- **预期收益**：收尾阻塞从 **8 ~ 150ms** 降至 **< 0.2ms**，显著降低数据库写 IOPS 峰值。

---

### P2：深度 CPU 与内存优化（长上下文与高并发吞吐，预计省 30 ~ 180 ms）

#### P2-1：替换标准库 JSON 为 `bytedance/sonic`
- **涉及文件**：`common/json.go`
- **方案**：在 `linux/amd64` 和 `linux/arm64` 下使用 build tag 将 `common.Marshal` / `common.Unmarshal` 切换为 `github.com/bytedance/sonic`（`go.mod` 中已有间接依赖），其他架构回退 `encoding/json`。
- **预期收益**：大请求/响应 JSON 编解码提速 **3~4 倍**（长上下文省 10~25ms）。

#### P2-2：消除 `jinzhu/copier` 反射深拷贝
- **涉及文件**：`common/copy.go`、`relay/compatible_handler.go:33`、`relay/claude_handler.go:34`
- **方案**：
  - 仅在真正修改字段时做浅拷贝 + 写时复制（Copy-on-Write），例如只修改 `Model`、`StreamOptions`、`Temperature` 时无需深拷贝庞大的 `Messages`、`Tools`、`System` 切片；
  - 若发生系统提示词注入，仅复制 `Messages` 切片头（`slices.Clone`）并替换首元素。
- **预期收益**：长上下文请求单次省 **5 ~ 30ms**，大幅减少堆分配与 GC 压力。

#### P2-3：预扣费 Token 快速估算 & 同协议直通快路径
- **涉及文件**：`controller/relay.go:187-200`、`service/token_counter.go`、`relay/compatible_handler.go`、`relay/claude_handler.go`
- **方案**：
  - 对信任额度充足或支持上游 `usage` 返回的场景，预扣阶段跳过 `CombineText` 拼接与 `tiktoken` 全文 BPE 分词，改用 `len(body)/4` 快速上界估算预扣，最终按上游真实 `usage` 精确结算（仅在上游未返回 `usage` 时再异步兜底分词）；
  - 同协议转发（如 OpenAI→OpenAI、Claude→Claude）且未配置复杂结构改写时，直接基于 `BodyStorage` 原始字节流用 `sjson` 局部替换 `model` / `stream_options` 透传，避免整包 `Unmarshal -> Convert -> Marshal`。
- **预期收益**：50k~100k token 长上下文 TTFB 前省 **25 ~ 130ms**。

#### P2-4：OpenAI 流式处理消除 1-Chunk 延迟与逐帧 Unmarshal
- **涉及文件**：`relay/channel/openai/relay-openai.go:121-145`、`relay/helper/stream_scanner.go:75-83`
- **方案**：
  - 取消对正常含内容 chunk 的 1-chunk 扣留（仅当帧包含 `"usage"` 或 `choices` 为空时特殊处理），首字到达即刻转发；
  - 上游支持 `include_usage` 时，用轻量检查（如 `bytes.Contains(data, "usage")`）跳过 99% 中间帧的完整 `Unmarshal`，仅在末尾确实未收到 `usage` 时再兜底统计；
  - `streamResponseWriter` 改为按时间间隔（如每 1s 或每 N 次写入）刷新一次 `SetWriteDeadline`，而非每次 `Write` 都调用。
- **预期收益**：OpenAI 流式 **TTFT 立省 15 ~ 50ms**，高并发流式 CPU 占用降 **60%~80%**。

#### P2-5：Redis 限流与配额原子更新合并为单 RTT
- **涉及文件**：`middleware/model-rate-limit.go`、`common/redis.go:277`
- **方案**：
  - `checkRedisRateLimit` 与 `recordRedisRequest` 改为单个 Lua 脚本（1 RTT 替代 3~5 RTT），且成功记录异步执行；
  - `RedisHIncrBy` 去掉“先 `TTL` 再 `TxPipeline(HIncrBy + Expire)`”的 2 RTT 模式，改用 1 条 Lua 脚本（`if EXISTS then HINCRBY`）保持原有 TTL 不变。
- **预期收益**：省 3~5 次 Redis RTT，高并发下 Redis QPS 压力直接减半。

---

## 四、B 类优化方案：秒级体感与「性能健康」TTFT 优化（1 ~ 30 秒+）

### S1：线路路由支持渠道亲和（保住上游 Prompt Cache，可省 3 ~ 12 秒）
- **现状问题**：`middleware/distributor.go:150` 中 `if !routeLineMatched` 导致**只要命中线路路由，就完全跳过渠道亲和**；同一线路下绑定多个渠道/账号时，请求按权重随机分散，导致长上下文（Claude / OpenAI / Codex）每轮对话上游 Prompt Cache 失效，Prefill 重算耗时暴涨 3~12 秒。
- **改造方案**：
  - 在 `service/route_line_select.go` 选渠逻辑中引入**线路内粘性（RouteLine Affinity）**：
    - 优先复用现有 Channel Affinity 提取的 session/conversation/token 指纹（或响应头 `prompt_cache_key` / `x-codex-turn-state`）；
    - 当粘性渠道仍在该线路当前最高优先级可用绑定中时优先命中；若渠道不可用/触发熔断则自动回退权重选渠并更新粘性映射。
- **预期收益**：多渠道线路长上下文 TTFT 降低 **3 ~ 12 秒**，同时显著降低上游缓存未命中费用。

### S2：基于 `perf_metrics` 的动态健康分与慢渠道避让（可省 1 ~ 15 秒）
- **现状问题**：`pkg/perf_metrics` 已持续采集各线路/模型的 TTFT、TPS、成功率，但仅用于前端展示，未参与路由调度；慢渠道/排队渠道只要不报错仍持续分流。
- **改造方案**：
  - 在内存中维护各渠道近 1~5 分钟的滑动窗口统计（EWMA TTFT、错误率、429 率）；
  - 同优先级多渠道选渠时，按 `有效权重 = 配置权重 × 健康因子(TTFT, 成功率)` 动态调整；对连续超时或 TTFT 显著劣化（如超过同组中位数 3 倍）的渠道自动降权或短时半开探测；
  - 可选：对关键高优线路的幂等/首包超时场景提供可配置的快速切换（Failover）。
- **预期收益**：上游波动/排队期间真实体感省 **1 ~ 15 秒**。

### S3：上游 HTTP 超时精细化与死连接主动探测（消除 10 ~ 300 秒长尾）
- **现状问题**：`service/http_client.go:49-60` 未配置 `DialContext` 超时、`TLSHandshakeTimeout`、`ResponseHeaderTimeout`，且默认 `RELAY_HTTP2_PING_IDLE_TIMEOUT=0`、`RELAY_TIMEOUT=0`。遇到 NAT 静默断连或上游挂起会长时间卡死。
- **改造方案**：
  - 显式配置：
    - `DialContext`：`Timeout: 10s`、`KeepAlive: 30s`（SOCKS5 代理改用支持 context 的 `ContextDialer`）；
    - `TLSHandshakeTimeout: 10s`；
    - `ExpectContinueTimeout: 1s`；
    - 可配置的 `ResponseHeaderTimeout`（如针对非长思考普通接口设 30~60s，长思考模型单独放宽或按渠道可配）；
  - 生产开启 `RELAY_HTTP2_PING_IDLE_TIMEOUT=20`、`RELAY_HTTP2_PING_TIMEOUT=10`，提前剔除死连接。
- **预期收益**：彻底消除连接半开导致的几十到 300 秒卡死长尾。

### S4：多模态外链图片并发下载与跨请求短缓存（可省 1 ~ 10+ 秒）
- **现状问题**：`service/token_counter.go:254`、`relay/channel/claude/relay-claude.go:389`、`relay/channel/gemini/relay-gemini.go:633`、`relay/channel/aws/adaptor.go:54` 均为 `for` 循环串行下载外链转 Base64，且缓存生命周期绑定单次 `gin.Context`（请求结束即销毁），多轮对话反复重复下载历史图片。
- **改造方案**：
  - 同一请求内多张外链图片使用 `errgroup` 限制并发度（如 4~8）并行下载；
  - 对外链 URL 的下载结果增加跨请求短 TTL LRU 缓存（按 URL + 大小上限做容量控制，防止内存膨胀）；
  - 上游原生支持 URL 的渠道尽量直接透传 URL。
- **预期收益**：多图/多轮视觉对话省 **1 ~ 10+ 秒**。

---

## 五、推荐实施路线

1. **阶段 1（当天可落地，零代码风险）**：完成 **P0 配置调优** + **S3 开启 `RELAY_HTTP2_PING_IDLE_TIMEOUT`**，观察数据库负载与长尾变化。
2. **阶段 2（核心降延迟，1~2 天）**：落地 **S1 线路内渠道亲和（针对 Codex/Claude 多渠道线路立竿见影）** + **P1-1 线路/计价全链路缓存** + **P1-2 订阅存在性缓存**。
3. **阶段 3（抗高并发，1~2 天）**：落地 **P1-3 异步批量日志与后置结算** + **P2-5 Redis Lua 合并** + **S3 精细化超时**。
4. **阶段 4（长上下文与智能调度，按需推进）**：落地 **P2-1~P2-4（sonic / 去反射深拷贝 / SSE 优化）**、**S2 动态健康分选渠**、**S4 多图并发缓存**。
