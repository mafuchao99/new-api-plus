# 模型请求状态与扣费查询对接指南

生图、对话等同步请求发生超时、断线或 502 后，可以用提交前保存的 ID 查询这次调用是否还在处理、是否扣费、预扣额度是否已退回。**先查原请求，避免直接重新生成。**

## 一分钟接入

1. 在客户端为每次独立提交生成一个 UUID，发送前把它与本地任务 ID、网关地址和密钥引用一起保存。同一次请求的网络重试必须复用该 UUID。确认需要发起新的生成任务时才换新 UUID。
2. 保持原模型接口和请求体不变，只需增加下面这一个请求头。
3. 正常收到结果时直接使用。没有收到完整结果时，用原 API Key 调用 `GET /v1/requests/status?client_request_id=原UUID`。查询不调用模型，也不收取模型费用。

```http
X-Oneapi-Client-Request-Id: 550e8400-e29b-41d4-a716-446655440000
```

| 请求头 | 用途 |
| --- | --- |
| `X-Oneapi-Client-Request-Id` | 客户端在发送前生成，传入后启用追踪和去重。区分大小写，允许 1～64 个英文字母、数字、下划线或短横线。 |
| `X-Oneapi-Request-Id` | 网关自动生成的响应头，收到后可另外保存。没有收到响应头时仍然可以按客户端 ID 查询。 |

**兼容旧客户端。** 单独发送 `X-Client-Request-Id` 会沿用原有转发逻辑，网关不会启用本功能的追踪或去重。两个头可以同时存在，网关仅使用 `X-Oneapi-Client-Request-Id` 做追踪和去重，并在转发前移除这个专用头。请确认客户端和中间代理能把它传到网关。

## 提交示例

示例在 Bash 中执行。`BASE_URL` 使用原模型网关根地址，不含末尾的 `/v1`。在环境变量 `API_KEY` 中配置控制台「令牌」创建的完整模型调用密钥（含 `sk-`）。请在后端保管密钥，个人设置中的管理访问令牌不能用于此接口。

```bash
BASE_URL="https://api.juaihub.cn"
JOB_ID="$(uuidgen)"
printf '请保存本次提交 ID %s\n' "$JOB_ID"

curl -sS -D response-headers.txt "$BASE_URL/v1/images/generations" \
  -H "Authorization: Bearer $API_KEY" \
  -H "X-Oneapi-Client-Request-Id: $JOB_ID" \
  -H 'Content-Type: application/json' \
  -d '{"model":"gpt-image-1","prompt":"一棵树"}'
```

模型名称请按实际可用模型替换。请求仍然同步返回原接口的结果。适用范围包括图片生成与编辑、Gemini `generateContent`、对话、Responses 等同步 HTTP POST 接口。异步任务、WebSocket 和控制台 Playground 不在本功能范围内。

## 查询示例

查询必须使用原请求的同一把模型密钥。即使提交时使用 Gemini 或 Claude 的鉴权头，查询时也请使用 `Authorization: Bearer sk-...`。两个查询参数任选一个，只传一次。查询时无需再传专用请求头。

**按客户端 ID 查询**，适用于客户端超时、502、没有收到任何响应头等情况。

```bash
curl -sS --get "$BASE_URL/v1/requests/status" \
  -H "Authorization: Bearer $API_KEY" \
  --data-urlencode "client_request_id=$JOB_ID"
```

**按网关 ID 查询**，适用于已经保存原响应头的情况。这里从提交示例保存的文件读取 ID。重复提交或查询响应中的系统 ID 属于新请求，请勿覆盖原 ID。

```bash
REQUEST_ID="$(awk 'tolower($1)=="x-oneapi-request-id:" {gsub(/\r/,"",$2); print $2}' response-headers.txt | tail -n 1)"
if [ -n "$REQUEST_ID" ]; then
  curl -sS --get "$BASE_URL/v1/requests/status" \
    -H "Authorization: Bearer $API_KEY" \
    --data-urlencode "request_id=$REQUEST_ID"
fi
```

## 响应与重试策略

`success` 仅表示查询本身是否成功。请同时读取 `data.status` 和 `data.billing_status`。例如，图片生成完成且扣费成功时，查询可能返回如下内容。

```json
{
  "success": true,
  "message": "",
  "data": {
    "request_id": "20261224153000123456789",
    "client_request_id": "550e8400-e29b-41d4-a716-446655440000",
    "model": "gpt-image-1",
    "status": "succeeded",
    "billing_status": "charged",
    "quota": 20000,
    "created_at": 1798099200,
    "completed_at": 1798099260
  }
}
```

时间字段是 Unix 秒。`quota` 是网关结算额度，未确认时可能省略。执行状态与扣费状态独立，免费模型也可以成功，失败请求也可能产生单独费用。

| 查询结果 | 建议客户端操作 |
| --- | --- |
| `status=processing`，可能伴随 `pre_charged` | 处理中，预扣金额尚未结算。建议间隔 3、5、10 秒逐渐延长查询间隔，设置等待上限。 |
| `billing_status=refunding` | 退款仍在处理，继续查询原请求。 |
| `status=succeeded` | 网关已完成调用。若客户端未收到图片，提示用户并保留 ID，避免自动重发。 |
| `billing_status=charged` | 已扣费，即使执行失败也不要自动重发。 |
| `status=failed` 且 `billing_status=not_charged` 或 `refunded` | 网关执行失败，确认未扣费或预扣已退回。仅在错误可恢复时考虑使用新 ID 再次提交。 |
| 执行或扣费状态为 `unknown` | 信息不足。处理中的请求可稍后再查，仍不明确时保留原 ID 供核查，不要自动重发。 |

**查不到记录不代表未扣费。** 例如请求还没到达追踪登记环节、记录过期或查询时使用其他密钥，都可能得到下面的结果。

```json
{"success":true,"message":"","data":{"status":"unknown","billing_status":"unknown"}}
```

## 常见 HTTP 返回码

| 场景 | HTTP | 处理方式 |
| --- | --- | --- |
| 提交 | 409 | 该密钥的客户端 ID 已登记，本次不会再次转发或预扣。按原客户端 ID 查询。 |
| 提交或查询 | 400 | 检查 ID 格式、重复请求头和查询参数。 |
| 查询 | 401 / 403 | 检查 API Key、密钥状态、账号状态和来源 IP 限制。 |
| 查询 | 429 | 降低轮询频率。 |
| 提交或查询 | 5xx、超时、断线 | 优先查询原 ID。查询本身出错时只重试查询，避免重发模型请求。 |

如果网关明确返回追踪登记不可用（HTTP 503），本次调用在预扣费前停止。通用代理 502 或 503 本身无法证明原请求有没有扣费。重试时不要绕开追踪。

## 使用边界

- 追踪从鉴权、限流和渠道分配后开始。提前被拒绝的请求可能没有记录。网关内部切换渠道会沿用同一条追踪记录。
- 同一把 API Key 的所有支持接口共享客户端 ID。不同密钥可以使用相同 ID，互相查不到记录。只读查询允许过期或额度耗尽的密钥核查历史，禁用密钥、封禁账户和不符合 IP 限制的请求会被拒绝。
- 记录从登记时起保留 24 小时，查询不会续期。去重仅在记录存在时生效。记录过期、丢失或被淘汰后，同一 ID 可能再次被受理。服务端需使用 Redis 6 或更高版本，多实例共享同一个 Redis。
- 连续处理超过 1 小时或退款超过 5 分钟仍无确认时，相应状态暂时显示为 `unknown`，保留期内仍可接收最终更新。
- 没有追踪记录时，用系统 ID 查询可能返回消费日志中的 `recorded_quota`。它只供核对，不能单独证明执行或结算成功。
- 本接口反映网关执行与计费状态，无法确认供应商在断线后是否继续生成，也无法确认客户端是否收到图片。追踪记录不保存图片、提示词或响应正文，不支持补发结果。
