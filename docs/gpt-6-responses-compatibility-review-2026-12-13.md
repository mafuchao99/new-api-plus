# GPT-6.x 与 GPT-6.3 Astra 协议兼容性审查

- 审查日期为 2026-12-13（Asia/Shanghai）。
- new-api 首次审查基线为 `666e631718894e2e9c79c9ce41605d1531c75956`，审查范围包括该提交及其上下游调用链。
- 第二轮审查基线为 `44ce165cbbfb6eedfb98bf9b028d22e7413a107e`，重点核对自动路由后的出站请求、客户端响应、用量与日志。
- 第三轮审查基线为 `fb38dc77064df7246a05f8dc2aeb3b4e2025c9b7`，重点复核第 11–18 项的修复及跨协议、多轮和参数覆盖场景。
- 第四轮审查基线为 `4df370afc6d2050663e8ea6baeba7bf3551c2757`，复核第 19–28 项，补测终止事件顺序、缓存字段变体和带条件的参数覆盖。
- 第五轮审查基线为 `31e941c6eaf7c065b4ce1bbd504e1cab913979c8`，沿线路定价、用量转换和最终结算复核倍率、按次与表达式计费。
- 第六轮审查基线为 `b690f275a1d06dc1fa80fb4932b61c1fd51a1266`，2026-12-15 复核 Codex 工具调用、异常断流、计费回退与协议转换。
- 对照版本为 [sub2api v0.2.29](https://github.com/Wei-Shaw/sub2api/tree/v0.2.29)，提交为 `b0d97176144fddc6e860a011bb43e10397650165`。

## 复审结论

**第六轮第 44–53 项已完成本地修复和回归。** [第六轮 Codex 工具调用完整性修复记录](#第六轮-codex-工具调用完整性修复记录)列出了复现输入、修复方式、计费变化及复跑命令。常规长脚本经本地模拟的 Codex 与 OpenAI 线路均可完整转发。已复现的丢帧、截断和转换问题不足以证明线上 `exec` 尾部出现额外字符的来源。

| 编号 | 影响范围 | 修复后行为 |
| --- | --- | --- |
| 44–46 | 原生和转换后的 Responses 流 | 异常结束、坏帧和写入失败向调用方报错。多行 SSE 组装后再解析 |
| 47–48 | 本地用量估算 | 同一调用的脚本只计一次，历史调用参数与执行结果参与输入估算 |
| 49–51 | Chat、Messages 经 Responses 转换 | 补齐最终帧参数并按调用去重。Chat 保留自定义工具，无法表达该类型的目标协议明确报错 |
| 52–53 | 请求过滤 | 保留大整数。图片工具被移除后，无法满足的工具选择在本地返回 400 |

### 第五轮结论

**第五轮第 40–43 项已修复。** 同一组 172 个本地线路计费场景，基线通过 92 个，修复后全部通过。下表中的额度来自固定测试配置。计算过程、Compact 换价、空流和失败请求的处理见[第五轮线路计费修复记录](#第五轮线路计费修复记录)。

| 编号 | 影响 | 修复后实测 |
| --- | --- | --- |
| [40](#40-总量与单侧用量缺失) | 只报总量或单侧计数时可能少扣 | 总量 105、输出 5 可反推输入 100。仅有总量时估算拆分，合计仍为 105 |
| [41](#41-混合音频与按次价格) | 混合音频漏计文本，固定价可能结算为 0 | 同一份音频用量经原生 Responses、Chat 或 Messages 结算一致。按次单价 0.065 对应 32500 |
| [42](#42-终止帧明细合并与冲突处理) | 重复终止帧可能覆盖显式零值或混入冲突明细 | 首帧明确缓存读取 0 时保持 220 额度。首帧缺失、后续合法补报 80 时结算 76 |
| [43](#43-内置工具按实际调用计费) | 声明未调用也可能扣费，真实调用可能漏扣或重复扣 | 普通文本 220，一次联网搜索 5220，音频加一次联网搜索 5224。按次线路免工具附加费 |

### 第四轮结论

**第四轮第 29–39 项均已修复并通过本地回归。** 复审时还修复了流式退出与日志计数的两处并发问题。下表为修复后的结果，原始复现和修复前数值保留在[第四轮审查记录](#第四轮审查记录4df370af)。具体实现、验收用例和验证边界见[第四轮修复记录](#第四轮修复记录)。

| 编号 | 优先级 | 第四轮发现 | 修复后实测 |
| --- | --- | --- | --- |
| 29 | P0 | [终止事件先到而用量后到时仍使用估算](#29-终止事件先到而用量后到时仍使用估算) | 缺失、空对象、延迟和顶层用量均得到总量 105、写入 40，显式零值保留 |
| 30 | P1 | [缓存写入字段别名导致结算差异](#30-缓存写入字段别名导致结算差异) | 四种拼写均识别写入 40，示例额度为 116 |
| 31 | P1 | [失败终止帧可能被当作正常完成](#31-失败终止帧可能被当作正常完成) | 失败帧返回不可重试的错误，客户端只收到一次错误 |
| 32 | P1 | [工具与文本交替输出时关闭未打开的内容块](#32-工具与文本交替输出时关闭未打开的内容块) | 交替输出按 0、1、2 开闭，平行工具各自关闭一次 |
| 33 | P1 | [工具参数仅在完成事件提供时丢失](#33-工具参数仅在完成事件提供时丢失) | 按调用补齐缺失后缀，重复完成事件不会重复拼接 |
| 34 | P1 | [路由预览改变真实请求头和条件判断](#34-路由预览改变真实请求头和条件判断) | 条件按顺序执行，提前读取时不会看到后续写入的请求头 |
| 35 | P1 | [路由预览与实际覆盖使用不同输入](#35-路由预览与实际覆盖使用不同输入) | Chat 与 Messages 按转换和覆盖后的请求选路，降档保留采样零值 |
| 36 | P1 | [模型覆盖后的后缀与类型校验不完整](#36-模型覆盖后的后缀与类型校验不完整) | 合法后缀拆分并同步上下文，非法值在本地返回 400 |
| 37 | P1 | [拒绝消息转换后变成空回复](#37-拒绝消息转换后变成空回复) | Chat 保留拒绝字段，Messages 可见说明文本 |
| 38 | P2 | [推理用量明细在转换时归零](#38-推理用量明细在转换时归零) | 推理明细 3，输出 5，总量 105 |
| 39 | P2 | [Messages 输入用量与缓存分项重复](#39-messages-输入用量与缓存分项重复) | Messages 普通输入 56、读取 4、写入 40，内部输入仍为 100 |

### 第三轮问题的复核状态

`4df370af` 已修复第 19–28 项原始示例，仓库已有的相关回归测试通过。下表标出仍需补测的组合和相关兼容差异。[第三轮问题修复记录](#第三轮问题修复记录1928)保留该提交的实现说明。

| 编号 | 优先级 | 第三轮发现 | 原观察结果 | 状态 |
| --- | --- | --- | --- | --- |
| 19 | P0 | [Messages 流式工具调用缺少结束事件](#19-messages-流式工具调用缺少结束事件) | 工具参数已发出，最后一个内容块和整条消息均未关闭 | 原例已修复，另见 29、32、33 |
| 20 | P0 | [终止事件丢失用量及结束原因](#20-终止事件丢失用量及结束原因) | 上游总量 105，Chat 和原生 Responses 内部分别估为 27、26，缓存写入均归零 | 完整用量首帧已修复，另见 29–31、38 |
| 21 | P1 | [覆盖后按错误协议校验或漏检](#21-覆盖后按错误协议校验或漏检) | 两条路径将 Astra 的 `none` 发往上游，日志档位仍为 `high` | 原例已修复，另见 35、36 |
| 22 | P1 | [覆盖改变档位后仍走原路由](#22-覆盖改变档位后仍走原路由) | Sol 带工具从 `none` 改为 `high` 仍发往 Chat | 无条件 Chat 覆盖已修复，另见 34–36 |
| 23 | P1 | [全局策略与纯 Chat 路由冲突](#23-全局策略与纯-chat-路由冲突) | Chat 地址收到含 `input` 的 Responses 请求体 | 已修复 |
| 24 | P1 | [Messages 多轮工具调用丢失历史文本](#24-messages-多轮工具调用丢失历史文本) | 调用和结果仍有关联，助手说明变成空字符串 | 已修复 |
| 25 | P1 | [高级自定义转换丢失系统提示词](#25-高级自定义转换丢失系统提示词) | 上游 `instructions` 和 `input` 均无渠道提示词 | 已修复 |
| 26 | P2 | [Messages 客户端缓存写入量为零](#26-messages-客户端缓存写入量为零) | 内部写入量 40，客户端收到 0 | 原例已修复，另见 30、39 |
| 27 | P2 | [覆盖复检的类型和字段边界](#27-覆盖复检的类型和字段边界) | 类型错误跳过复检，`logprobs` 残留，移除档位后日志未清空 | 原例已修复，另见 36 |
| 28 | P2 | [高级自定义转换错误码不一致](#28-高级自定义转换错误码不一致) | 同一旧式 `functions` 请求分别返回 500 和 400 | 已修复 |

[第三轮验证范围](#第三轮验证范围)区分仓库已有检查、临时复现和建议补充的验收用例。第 09、10 项继续保留原决定。

### 第二轮问题的复核状态

| 编号 | 优先级 | 复审发现 | 原观察结果 | 状态 |
| --- | --- | --- | --- | --- |
| 11 | P0 | [混合输出丢失工具调用](#11-混合输出丢失工具调用) | 先输出文本再调用工具，流式和非流式均返回 `stop` | 部分修复，见 19、24 |
| 12 | P0 | [缓存写入用量丢失](#12-缓存写入用量丢失) | 写入量从 40 变为 0，示例结算从 116 降至 106 | 正常完成路径已修复，见 20、26 |
| 13 | P1 | [高级自定义渠道被提前拒绝](#13-高级自定义渠道被提前拒绝) | 已配置 Chat 转 Responses 仍收到 400 | 显式转换可用，见 23、25、28 |
| 14 | P1 | [参数覆盖后校验和日志失效](#14-参数覆盖后校验和日志失效) | 本地最终请求为 `none`，日志仍为 `high` | 部分修复，见 21、22、27 |
| 15 | P1 | [转换丢失请求字段](#15-转换丢失请求字段) | 工具严格模式、缓存设置及渠道已允许的字段丢失 | 已修复 |
| 16 | P1 | [Messages 强制工具选择丢失](#16-messages-强制工具选择丢失) | 保留了工具定义，未传递指定调用的工具 | 已修复 |
| 17 | P2 | [Codex 重复注入系统提示词](#17-codex-重复注入系统提示词) | 开启渠道提示词覆盖时，同一段文字出现两次 | 已修复 |
| 18 | P2 | [下划线推理后缀未解析](#18-下划线推理后缀未解析) | 能识别 Astra，但 `_MAX` 和 `_NONE` 仍留在模型名里 | 已修复 |

[第二轮问题修复记录](#第二轮问题修复记录1118)保留该提交的实现说明。原观察结果和[第二轮验证范围](#复审验证范围)对应 `44ce165cb`，状态栏反映 `fb38dc770` 的复核结果。

## 首次审查问题的复核状态

第 01–08 项在 `44ce165cb` 中完成基础修复，下表注明后续发现的相关场景。第 09、10 项维持原决定，保留请求体透传语义、手动定价与权限边界。

| 编号 | 优先级 | 触发条件 | 原影响 | 状态 |
| --- | --- | --- | --- | --- |
| 01 | P0 | Chat 携带工具，未命中转 Responses 策略 | 工具请求仍发往 Chat | 基础路由已修复，另见 22、23 |
| 02 | P0 | 请求包含 `top_logprobs` 或日志概率相关的 `include` 项 | 部分不兼容字段仍发往上游 | 基础清理已修复，另见 27 |
| 03 | P0 | Astra 使用 `none` 或 `minimal` | 未提前拒绝，`none` 还会保留部分采样参数 | 基础校验已修复，另见 21、27 |
| 04 | P1 | 模型后缀与请求体显式档位冲突 | 持久推理可能被改成固定档位 | 已修复 |
| 05 | P1 | 会话使用 `configuration_update` | 日志仍记录顶层档位 | 会话更新已修复，另见 21、27 |
| 06 | P1 | Codex Compact 使用推理后缀 | 发往上游的模型名仍带后缀 | 已修复 |
| 07 | P1 | Messages 指定 `output_config.effort` | 经 OpenAI 兼容路径转换后丢失 | 已修复（含 16 `tool_choice` 补齐） |
| 08 | P2 | 带供应商前缀、非标准拼写或相似模型名 | 兼容规则漏用或误用 | 已修复（含 18 下划线后缀） |
| 09 | P2 | 开启全局或渠道请求体透传 | 适配器中的规则不执行 | 不修复（保持透传语义） |
| 10 | 部署前核对 | 只配置基础模型，客户端使用后缀名 | 可能在选渠或价格检查时失败 | 不修复（维持手动定价与权限边界） |

下文第 01–10 项保留首次审查时的现象和验收建议。历史记录中的行号可能随提交移动。当前状态以文首第四轮结论和第三轮复核状态为准。

**首次审查范围**：运行了本地 Go 测试，另用临时 Go 程序调用转换器、序列化结果并检查默认配置。未向真实 OpenAI 或 Codex 上游发请求，也未读取生产环境渠道、价格或用户配置。模型能力以参考版本的代码和测试为依据，文中可能出现的上游错误属于风险判断。部分问题来自既有转换链路，不能全部归因于本次提交。

## 已覆盖的行为

- [请求 DTO](../dto/openai_request.go#L840) 使用原始 JSON 保留 `input`、`tools`，新增的 [Reasoning.Experimental](../dto/openai_request.go#L1035) 能保留 `reasoning.experimental.persistent.deadline`。已有 [DTO 回归测试](../dto/openai_codex_request_test.go#L63) 覆盖 `clock`、`configuration_update` 和深拷贝后的序列化。
- [OpenAI Chat 转换](../relay/channel/openai/adaptor.go#L314) 已处理常规 GPT-6 请求的 `max_tokens` 到 `max_completion_tokens` 转换，以及首条 `system` 消息到 `developer` 的转换。
- [推理后缀解析](../setting/reasoning/suffix.go#L30) 支持标准的 `gpt-6.3-astra-2026-12-11-max`，去掉 `-max` 后保留日期。已有的[后缀测试](../setting/reasoning/suffix_test.go#L9)覆盖了 `gpt-5.1-codex-max` 和 `qwen-max` 等真实模型名。
- [Codex 普通 Responses 转换](../relay/channel/codex/adaptor.go#L94) 补齐 `instructions`，设置 `store=false`，清除 `max_output_tokens`、`temperature` 和 `top_p`。Compact 有独立的字段约定。

## 复现环境

第 01–10 项中的请求示例使用 POST。建议将测试渠道指向可记录请求的本地模拟上游，使用测试凭据，检查最终请求路径、JSON、调用次数和消费日志。对比转换结果时先关闭全局与渠道透传，清空参数覆盖，并为测试使用的完整模型名配置渠道和价格。第 09、10 项分别改变这些前提。

排查时可以按请求经过的顺序定位。

1. [分发中间件](../middleware/distributor.go#L106)与[线路筛选](../service/route_line_select.go#L278)处理模型权限和选渠。Compact 入口还会为内部模型名添加 [`-openai-compact`](../middleware/distributor.go#L474)。
2. [控制器](../controller/relay.go#L154)在转发前检查价格并计算预扣。若请求在这里失败，适配器没有机会拆分推理后缀。
3. [模型映射](../relay/helper/model_mapped.go#L16)解析渠道重定向。模型能力应以本次尝试实际使用的上游模型为准，用户提交的公开模型名仍用于追踪原始请求。
4. [Chat](../relay/compatible_handler.go#L74)、[Messages](../relay/claude_handler.go#L135) 和 [Responses](../relay/responses_handler.go#L58) 各自选择转换或透传路径。原生 Responses 在适配后应用参数覆盖，[Chat 转 Responses](../relay/chat_completions_via_responses.go#L116) 在协议转换前应用覆盖。只测试适配器无法证明最终出站请求正确。

## 首次审查记录（666e63171）

### 01 · 携带工具的 Chat 请求仍可能走 Chat

**复现**：向 `/v1/chat/completions` 提交以下请求，保持默认的 Chat 转 Responses 策略。

```json
{
  "model": "gpt-6.3-astra",
  "messages": [{"role": "user", "content": "请调用 ping"}],
  "tools": [{
    "type": "function",
    "function": {"name": "ping", "parameters": {"type": "object", "properties": {}}}
  }]
}
```

[默认配置](../setting/model_setting/global.go#L48)关闭协议转换。[策略判断](../service/openaicompat/policy.go#L5)还要求渠道和模型正则均匹配。首次审查时，调用方只传入原始模型名。即使管理员配置了匹配 GPT-6.3 的正则，`public` 映射到 `gpt-6.3-astra` 时仍可能漏掉。临时验证中默认策略返回 `false`，Chat 转换结果保留了工具定义。[复审版本](../relay/chat_completions_via_responses.go#L26)已同时检查原始名与映射名。

参考版本的[模型能力判断](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/openai/constants.go#L359)与[原生 Chat 限制](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_gateway_chat_completions_raw.go#L98)区分以下情况。

| 上游模型 | 有非空 `tools` 或 `functions` 时的参考行为 |
| --- | --- |
| GPT-6.1 Sol / Terra、GPT-6.2 Sol / Astra、GPT-6.3 Astra | 需要 Responses |
| GPT-6 Sol / Luna | 推理档位不是 `none` 时需要 Responses |

**建议与验收**：在非透传模式下，根据映射后的模型和渠道能力选择接口。支持 Responses 时复用现有转换链，并把结果转换回客户端请求的格式。仅支持 Chat 时返回可读的 400，不发送已知不兼容的请求。普通无工具请求继续遵循原策略。

单独测试旧式 `functions` 和 `function_call`。[当前转换器](../service/openaicompat/chat_to_responses.go#L291)主要读取 `req.Tools`。若尚未支持旧式字段的等价转换，应明确拒绝，避免转换后静默丢失函数定义。流式和非流式都需检查工具名称、参数、调用 ID 和工具结果的对应关系。

### 02 · 采样字段只清理了一部分

**复现**：分别通过 OpenAI 和 Codex 渠道向 `/v1/responses` 发送以下请求。

```json
{
  "model": "gpt-6.3-astra",
  "input": "hi",
  "reasoning": {"effort": "high"},
  "temperature": 0.5,
  "top_p": 0.7,
  "top_logprobs": 2,
  "include": ["message.output_text.logprobs", "reasoning.encrypted_content"]
}
```

两种渠道均删除了 `temperature` 和 `top_p`，但保留了 `top_logprobs: 2` 和两个 `include` 项。Chat 路径同时传入 `logprobs: true`、`top_logprobs: 2` 时，前者被删除，后者单独留在请求中。

对照[参考实现](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_gateway_request_body.go#L1820)，上例的 OpenAI 出站请求应为：

```json
{
  "model": "gpt-6.3-astra",
  "input": "hi",
  "reasoning": {"effort": "high"},
  "include": ["reasoning.encrypted_content"]
}
```

**建议与验收**：统一检查 [Chat](../relay/channel/openai/adaptor.go#L345)、[OpenAI Responses](../relay/channel/openai/adaptor.go#L628) 与 [Codex Responses](../relay/channel/codex/adaptor.go#L137)。在模型不接受采样参数时移除相关字段及所有重复的 `message.output_text.logprobs`，保留其他 `include` 项及其顺序。Codex 继续遵守自己的字段约定。增加反例，确认允许采样的模型仍能保留显式的 `temperature: 0`、`top_p: 0` 等值。

### 03 · 推理档位需要按具体模型校验

**复现**：以下两个 `/v1/responses` 请求均能通过本地适配器。

```json
{"model":"gpt-6.3-astra-none","input":"hi","temperature":0.5,"top_p":0.7}
```

```json
{"model":"gpt-6.3-astra","input":"hi","reasoning":{"effort":"minimal"}}
```

第一例在 OpenAI 路径被改成 `reasoning.effort="none"`，采样参数也被保留。第二例仍带 `minimal`。首次审查时仅判断 GPT-6 家族。复审版本已加入[按型号校验](../dto/gpt6.go#L107)。

| 具体模型 | `none` | `minimal` | 参考实现接受的常规推理档位 |
| --- | --- | --- | --- |
| GPT-6 Sol / Luna | 允许 | 本次未确认 | `low`、`medium`、`high`、`xhigh`、`max` |
| GPT-6.1 Terra | 允许 | 拒绝 | 同上 |
| GPT-6.1 Sol、GPT-6.2 Sol / Astra、GPT-6.3 Astra | 拒绝 | 拒绝 | 同上 |

依据为 [sub2api 档位校验](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/openai/constants.go#L365)与[原生 Responses 测试](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_gpt63_test.go#L363)。表中未列出的型号和取值需单独核对，避免直接套用全家族限制。

**建议与验收**：覆盖 Chat 的 `reasoning_effort`、Responses 的 `reasoning.effort`、Messages 的 `output_config.effort` 和模型后缀。对映射后明确不支持的档位返回 400，提示可用值，不重试、不调用上游。使用日期快照、公有别名和原始模型名各测一次。**GPT-6.3 Codex 的 `disabled` 表示持久推理，不能当成 `none` 处理。**

### 04 · 推理后缀覆盖显式偏好

**复现**：向普通 `/v1/responses` 提交以下请求。

```json
{"model":"gpt-6.3-astra-max","input":"hi","reasoning":{"effort":"disabled"}}
```

[OpenAI](../relay/channel/openai/adaptor.go#L603) 和 [Codex](../relay/channel/codex/adaptor.go#L101) 都把出站模型改为 `gpt-6.3-astra`，同时把 `disabled` 改成了 `max`。这会改变客户端要求的推理模式。[Chat](../relay/channel/openai/adaptor.go#L324) 也会直接覆盖显式 `reasoning_effort`。

**建议与验收**：建议把后缀视为缺省值。剥离已识别的后缀后，仅在请求未显式指定档位时填入推导值。若某些渠道把后缀作为强制策略，应明确配置冲突处理方式，保留管理员有意设置的覆盖规则。该优先级是本项目的设计建议。

至少覆盖“只有后缀”“只有显式值”“两者冲突”“管理员强制覆盖”四种组合。核对最终模型、档位和日志，同时检查 `summary`、`mode`、`context`、`experimental` 均未被整个替换。

### 05 · 会话中途切换推理模式后，日志仍显示旧值

**复现**：向 `/v1/responses` 发送以下含会话更新的请求。

```json
{
  "model": "gpt-6.3-astra",
  "reasoning": {"effort": "low"},
  "input": [
    {"role": "user", "content": "continue"},
    {"type": "configuration_update", "reasoning": {"effort": "disabled"}}
  ]
}
```

适配器保留了原始 `input`，但 `RelayInfo.ReasoningEffort` 仍为 `low`。[消费日志](../service/log_info_generate.go#L71)读取该值，无法体现会话已切换到持久推理。另一个入口是 `reasoning.experimental.persistent`，这种请求可以完全不带顶层 `effort`。

**建议与验收**：区分客户端顶层偏好和本轮生效模式。读取最后一条包含有效推理档位的 `configuration_update`，忽略没有档位、空值或无法识别的尾部更新。仅为记录日志时，不改写历史输入或重排数组，避免影响提示词缓存。可单独记录持久推理状态和来源。

| 顶层配置 | 按出现顺序排列的更新 | 建议记录的本轮状态 |
| --- | --- | --- |
| `low` | `disabled` | 持久推理 |
| `low` | `disabled`、`high` | `high` |
| `low` | `disabled`、空对象、未知值 | 持久推理 |
| 仅含 `experimental.persistent.deadline="24h"` | 无 | 持久推理，来源为实验字段 |

**可选运营功能**：参考版本还提供[分组推理上限](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_reasoning_effort_policy.go#L531)。如果引入限制，需要同时处理实验字段、顶层 `disabled` 和会话更新三种入口。未配置上限时保留请求。配置后只处理当前生效的设置，避免过期的历史更新触发拒绝。详细用例见[持久推理测试](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_gpt63_test.go#L26)。

### 06 · Codex Compact 在解析推理后缀前返回

**复现**：通过 Codex 渠道向 `/v1/responses/compact` 提交以下请求，并与普通 `/v1/responses` 对比。

```json
{"model":"gpt-6.3-astra-max","input":[{"role":"user","content":"hi"}]}
```

[Compact 内部后缀](../setting/ratio_setting/compact_suffix.go#L5)和推理后缀承担不同用途。[模型映射](../relay/helper/model_mapped.go#L23)先处理内部的 `-openai-compact`，随后 [Codex 适配器](../relay/channel/codex/adaptor.go#L100)在解析 `-max` 前返回。临时调用该适配器时，Compact 出站模型仍为 `gpt-6.3-astra-max`，普通请求则为 `gpt-6.3-astra`。

**建议与验收**：在 Compact 提前返回前完成模型后缀解析和日志赋值，保留 Compact 独立的字段处理。两种端点均应正确识别 `-max`，并按第 04 项保留显式档位。保留内部 Compact 选渠与定价标识，避免把内部后缀发往上游。复查 [Compact 字段测试](../relay/responses_handler_test.go#L11)，确保 Codex 的 `tools`、`reasoning`、`text` 不丢失，也不把这些专用字段无条件加到 OpenAI Compact 请求。

### 07 · Messages 转 OpenAI 丢失推理档位

**复现**：向 `/v1/messages` 发送以下请求，选择 OpenAI 渠道，分别关闭和开启匹配该模型的 Chat 转 Responses 策略。

```json
{
  "model": "gpt-6.3-astra",
  "messages": [{"role": "user", "content": "hi"}],
  "max_tokens": 200,
  "output_config": {"effort": "max"}
}
```

[ClaudeToOpenAIRequest](../service/convert.go#L35) 只在 OpenRouter 分支读取 `GetEfforts()`。普通 OpenAI 分支没有生成 `reasoning_effort`。继续调用 [Chat 转 Responses](../service/openaicompat/chat_to_responses.go#L397) 时也没有可供转换的值。两步的序列化结果都缺少客户端要求的 `max`。

**建议与验收**：在目标模型支持时，显式映射 `output_config.effort`。Chat 出站应带 `reasoning_effort="max"`，Responses 出站应带 `reasoning.effort="max"`。检查有无后缀、模型映射、`thinking.type="disabled"` 和冲突输入。参考版本将 Anthropic 的关闭思考语义映射为 `none`，再按模型能力校验，不能直接映射为 Codex 持久推理的 `disabled`。参见 [Anthropic 转 Responses](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/anthropic_to_responses.go#L469)。

### 08 · 模型识别过宽，又遗漏部分别名

首次审查时，[模型家族识别](../dto/gpt6.go#L69)使用 `gpt-6` 前缀，[后缀解析](../setting/reasoning/suffix.go#L30)则对原始字符串做区分大小写的匹配。两处对模型名的处理并不一致。

| 输入 | 首次审查时的行为 | 建议验收结果 |
| --- | --- | --- |
| `gpt-6.3-astra-2026-12-11-max` | 正确解析 | 保留日期，推导 `max` |
| `openai/gpt-6.3-astra-max` | 实测 OpenAI Responses 保留了 `-max` 和 `temperature` | 按已知模型匹配能力，按渠道约定保留或处理供应商前缀 |
| `GPT_6.3_ASTRA` | 未匹配家族 | 在明确支持该别名的路径识别 |
| `gpt-60-custom` | 误匹配 GPT-6 | 不触发 GPT-6 规则 |
| `gpt-5.1-codex-max`、`qwen-max` | 保留真实模型名 | 维持现状 |

**建议**：为能力判断生成规范化的匹配名称，保留原始请求名、渠道映射名和日期快照。用明确的模型边界匹配已知型号，避免全局替换自定义部署名。参考 [GPT63ModelID](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/openai/constants.go#L264) 和[快照、别名测试](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_gpt63_test.go#L242)。

### 09 · 开启请求体透传后，兼容处理不生效

**复现条件**：重复第 02、03 项，分别只开启全局 `pass_through_request_enabled` 和只开启渠道 `pass_through_body_enabled`，检查实际发出的请求体。

[Chat 透传](../relay/compatible_handler.go#L107)读取原始请求体。[Responses 透传](../relay/responses_handler.go#L69)对普通 Responses 另有图像生成工具过滤，但不会执行本次适配器新增的后缀拆分、档位处理和采样字段清理。参考版本的[原生、映射和透传测试](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_gpt63_test.go#L363)对这些路径设置了统一预期。

**建议与验收**：先明确站点对透传的承诺。依赖现有行为的渠道应保留默认语义。若提供可选的 GPT 兼容处理，只操作明确指定的字段，保留未知扩展字段、显式零值、历史输入及既有工具过滤行为。测试全局、渠道、均关闭三种组合，并检查原始请求名与映射模型名不同时的出站结果。

### 10 · 默认模型目录、选渠与定价需要联合检查

[OpenAI 模型列表](../relay/channel/openai/constant.go#L49)、[Codex 模型列表](../relay/channel/codex/constants.go#L8)、[内置模型倍率](../setting/ratio_setting/model_ratio.go#L99)和[缓存倍率](../setting/ratio_setting/cache_ratio.go#L39)在审查基线上均未列出 GPT-6.x。模型列表影响预设选项，部署中可以另行配置渠道和价格。

**本地验证**：初始化默认倍率后，`GetModelRatioOrPrice` 对 `gpt-6.3-astra` 和 `gpt-6.3-astra-max` 均未找到已配置的价格或倍率。[FormatMatchingModelName](../setting/ratio_setting/model_ratio.go#L719) 也保留了完整的 `-max` 名称。

| 测试配置 | 当前需要检查的行为 |
| --- | --- |
| 只为基础模型配置渠道和价格，客户端请求 `-max` | [缓存选渠](../model/channel_cache.go#L117)、[数据库选渠](../model/ability.go#L108)和[线路模型匹配](../model/channel_satisfy.go#L48)可能找不到渠道 |
| 渠道包含完整后缀名，只为基础模型配置价格 | [价格检查](../relay/helper/price.go#L257)按原始名称查找。在未启用自用模式、未允许未定价模型且无其他适用定价时，可能提前失败 |
| 两个名称都有独立的渠道和价格 | 应优先使用精确配置，不能让基础模型覆盖独立线路价 |
| 请求另带 Compact 标识或使用锁定线路 | 检查选渠、预扣、最终结算与日志是否采用预期的线路和计价名称 |

**部署建议**：在引入自动回退前，可以直接使用基础模型名，并在请求体中传 `reasoning.effort="max"`。若要对外提供后缀名，先确认该名称拥有相应的模型权限、渠道和价格。价格按站点实际成本核定，分别检查输入、输出、缓存读取及适用的缓存写入设置。

**实现建议**：如需自动回退，优先精确匹配，仅对已知推理后缀尝试基础模型。权限检查不能因名称回退而扩大访问范围。同步检查渠道映射、线路独立价格、用户倍率、Compact 计价和日志，覆盖有缓存与无缓存两条路径。避免仅修改全局名称匹配函数就改变既有定价。

## 首次审查的回归检查与实施顺序

### 已运行的本地检查

首次审查时已有测试均通过。复审版本已补充 [Chat 转 Responses 的独立测试](../service/openaicompat/chat_to_responses_test.go#L12)。以下命令不包含临时复现用例。

```bash
go test -count=1 ./dto ./relay ./relay/channel/openai ./relay/channel/codex \
  ./setting/reasoning ./service/openaicompat ./setting/ratio_setting ./relay/helper
go test -count=1 ./service -run 'ChatCompletions|Responses|ClaudeToOpenAI|Reasoning'
```

### 建议新增的验收用例

| 阶段 | 场景 | 关键断言 |
| --- | --- | --- |
| 1. 请求兼容 | 01–03，覆盖原生、映射、流式、非流式 | 模拟上游收到正确路径与完整 JSON。明确不支持的档位返回 400，上游调用次数为 0 |
| 2. 推理语义 | 04–07，覆盖显式参数、后缀、会话更新、Compact、Messages | 检查实际出站档位、持久推理字段、历史输入和日志。确保跨协议转换不丢工具结果 |
| 3. 配置兼容 | 08–09，覆盖日期快照、别名、旧模型、请求体透传 | 已知模型命中规则，自定义名称不被误改，透传行为与配置一致 |
| 4. 运营与计费 | 10，覆盖精确名、基础名、独立线路价、模型限制和 Compact | 核对实际渠道、预扣、结算及日志，保留原有权限边界和独立价格 |

修复后先使用模拟上游验证最终请求，再在可用的测试渠道做小范围联调。真实上游验证应记录渠道类型、实际模型、请求路径和脱敏后的响应错误，以便区分参考版本的兼容策略与具体供应商的行为。

## 修复记录与决策说明（2026-12-13）

### 本次提交的修复内容（01–08）

1. **01 · Chat / Messages 携带工具调用自动路由 Responses**
   - 在 [dto/gpt6.go](../dto/gpt6.go) 新增 `RequiresResponsesForToolCalls`、`HasChatToolDefinitions`、`HasLegacyFunctions`、`HasClaudeToolDefinitions`，精确区分必须走 Responses 的型号（GPT-6.1 Sol/Terra、GPT-6.2 Sol/Astra、GPT-6.3 Astra）与仅非 `none` 档位需要 Responses 的型号（GPT-6 Sol/Luna）。
   - 在 [relay/chat_completions_via_responses.go](../relay/chat_completions_via_responses.go)、[relay/compatible_handler.go](../relay/compatible_handler.go) 与 [relay/claude_handler.go](../relay/claude_handler.go) 统一路由判断：全局策略同时匹配原始模型名与映射后的 `UpstreamModelName`；非透传模式下，遇到必须走 Responses 的 GPT-6 工具请求时，对 OpenAI / Azure / Codex 渠道自动转走 `chatCompletionsViaResponses` 并将响应转换回客户端格式，OpenRouter 继续走自己的 Chat 路径。其余渠道在未命中全局策略时返回 HTTP 400 和 `SkipRetry`，包括第 13 项中的高级自定义渠道。
   - 在 [service/openaicompat/chat_to_responses.go](../service/openaicompat/chat_to_responses.go) 中明确拒绝旧式 `functions`/`function_call`（返回 400，避免转换时静默丢失函数定义），并在 `reasoning_effort="none"` 时不再强行设置 `summary="detailed"`。
2. **02 · 适配器清理采样与 logprobs 字段**
   - 在 [dto/gpt6.go](../dto/gpt6.go) 新增 `StripGPT6ResponsesLogprobsInclude`，移除 `include` 中所有 `message.output_text.logprobs` 并保留其余项与顺序。
   - 在 [relay/channel/openai/adaptor.go](../relay/channel/openai/adaptor.go)（Chat 与 Responses）和 [relay/channel/codex/adaptor.go](../relay/channel/codex/adaptor.go) 清理 `top_logprobs` 及 Responses `include` 中的 `message.output_text.logprobs`。OpenAI 路径在允许采样的场景（如 `gpt-6-sol` 使用 `none`）保留显式 `0` 值。Codex 普通请求仍移除 `temperature` 和 `top_p`。
3. **03 · 按具体 GPT-6 型号前置校验推理档位**
   - 在 [dto/gpt6.go](../dto/gpt6.go) 实现 `ValidateGPT6ReasoningEffort`：对 `gpt-6.3-astra`、`gpt-6.2-sol/astra`、`gpt-6.1-sol` 拒绝 `none` 与 `minimal`，对 `gpt-6.1-terra` 拒绝 `minimal` 并允许 `none`，同时显式放行 GPT-6.3 Codex 持久推理 wire 值 `disabled`。
   - 校验失败直接返回 HTTP 400 + `SkipRetry`，不触发渠道重试或上游调用。
4. **04 · 推理后缀改为缺省值，避免覆盖显式配置**
   - [relay/channel/openai/adaptor.go](../relay/channel/openai/adaptor.go) 与 [relay/channel/codex/adaptor.go](../relay/channel/codex/adaptor.go) 在剥离已识别后缀时，仅在请求体未显式指定 `effort` 且未配置 `reasoning.experimental.persistent` 时写入推导值，完整保留 `summary`、`mode`、`context`、`experimental`。
5. **05 · 根据 `configuration_update` 与持久推理设置记录推理模式**
   - 在 [dto/gpt6.go](../dto/gpt6.go) 实现只读解析 `ResolveResponsesEffectiveReasoningEffort`：按序扫描最后一条包含有效推理档位的 `configuration_update`（忽略尾部空项或未知值，不修改 `input` 原文以免破坏提示词缓存），并识别 `reasoning.experimental.persistent` 与 GPT-6.3 `disabled`，将本轮生效状态（如 `persistent` 或切换后的 `high`）写入 `RelayInfo.ReasoningEffort`。
6. **06 · Codex Compact 在提前返回前完成推理后缀解析与校验**
   - 在 [relay/channel/codex/adaptor.go](../relay/channel/codex/adaptor.go) 将模型后缀解析、档位校验和日志赋值提前到 `if isCompact` 之前，确保 Compact 出站模型名不再携带 `-max` 等后缀，同时保留 Compact 独立字段约定（不强制改写 `store=false`）。
7. **07 · `/v1/messages` 转 OpenAI 透传推理档位**
   - 在 [service/convert.go](../service/convert.go) 非 OpenRouter 分支中，将 `thinking.type="disabled"` 优先映射为 `reasoning_effort="none"`（不映射为 Codex 持久推理 `disabled`），其余情况透传 `output_config.effort` 到 `reasoning_effort`，下游 Chat 与 Chat 转 Responses 均可正确接收并校验。
8. **08 · 收紧模型识别边界并兼容供应商前缀与别名**
   - [dto/gpt6.go](../dto/gpt6.go) 已规范化模型能力匹配（兼容 `openai/` 前缀、大小写与下划线如 `GPT_6.3_ASTRA`、以及 `YYYY-MM-DD` 日期快照），按版本边界严格区分 `gpt-6` 与 `gpt-60-custom`，继续保留 `gpt-5.1-codex-max`、`qwen-max` 等真实模型名，并在 OpenAI Chat 适配层跳过 OpenRouter 分支。[后缀解析](../setting/reasoning/suffix.go#L30) 仍只接受连字符分隔的档位，见第 18 项。

### 不修复项及原因（09、10）

* **09 · 请求体透传模式（`pass_through_request_enabled` / `pass_through_body_enabled`）保持现状**
  - **原因**：开启请求体透传时跳过本次 GPT-6 适配逻辑。普通 Responses 仍执行既有的[图像生成工具过滤](../relay/responses_handler.go#L79)，不保证逐字节原样转发。已有依赖透传的渠道默认信任该行为；若在透传路径强行改写模型名、删除采样字段或拦截参数，既违背透传本身的契约，也容易对定制上游或扩展字段引入不可预期副作用。需要自动兼容清理的渠道保持默认的非透传模式即可。
* **10 · 默认模型目录与后缀名自动回退选渠/计价保持现状**
  - **原因**：
    1. 本项目已具备完整的后台手动模型定价、线路独立定价及动态计费表达式（含上下文阶梯翻倍），平时新模型与阶梯价格均按实际运营成本在后台维护，不依赖内置静态倍率表。
    2. 现代客户端（Codex CLI、OpenAI SDK、Claude Code、主流 Chat 客户端）均请求基础模型名（如 `gpt-6.3-astra`），并通过请求体参数指定推理强度；且各推理档位 token 单价一致，后台只需配置基础模型名即可覆盖全部强度，无需按每个强度重复配置价格。
    3. 若在选渠和计价阶段加入“`-max` 等后缀自动回退基础模型”，容易与本项目的令牌/分组模型权限边界、线路模型绑定、独立线路价及用户专属线路倍率产生隐式耦合和越权风险。若未来确实需要对外开放某个后缀别名，直接在后台为该别名显式配置渠道与价格更安全可控。

### 回归验证结果

已补充单元测试：[dto/gpt6_test.go](../dto/gpt6_test.go)、[setting/reasoning/suffix_test.go](../setting/reasoning/suffix_test.go)、[service/openaicompat/chat_to_responses_test.go](../service/openaicompat/chat_to_responses_test.go)、[relay/channel/openai/adaptor_test.go](../relay/channel/openai/adaptor_test.go)、[relay/channel/codex/adaptor_test.go](../relay/channel/codex/adaptor_test.go) 与 [relay/gpt6_compat_test.go](../relay/gpt6_compat_test.go)（含模拟上游验证 `/v1/responses` 出站路径、工具调用回转与 400 零上游调用）。本地执行以下命令全部通过：

```bash
go vet ./dto ./setting/reasoning ./relay/channel/openai ./relay/channel/codex ./service/openaicompat
go test -count=1 ./dto ./relay ./relay/channel/openai ./relay/channel/codex \
  ./setting/reasoning ./service/openaicompat ./setting/ratio_setting ./relay/helper
go test -count=1 ./service -run 'ChatCompletions|Responses|ClaudeToOpenAI|Reasoning'
go build ./...
```

## 第二轮审查记录（44ce165cb）

### 复审验证范围

除特别说明外，以下用例使用 `gpt-6.3-astra`，关闭全局和渠道请求体透传，关闭全局 Chat 转 Responses 策略，清空参数覆盖。需要触发自动路由时，使用第 01 项的 `ping` 工具请求。测试模型别名时应明确配置该别名的渠道、权限和价格，或直接调用适配器，避免在协议转换前就被选渠或价格检查拦截。

复审时在仓库根目录执行了以下检查，均通过。

```bash
go test -count=1 ./dto ./relay ./relay/channel/openai ./relay/channel/codex \
  ./setting/reasoning ./service/openaicompat ./setting/ratio_setting ./relay/helper ./service
go vet ./dto ./setting/reasoning ./relay/channel/openai ./relay/channel/codex ./service/openaicompat ./relay
go build ./...
```

另用 Go 的 `-overlay` 临时加载测试，分别调用请求转换器、路由判断、响应处理器和普通倍率结算函数。第 11、12 项使用内存中的 JSON 和 SSE 响应，第 13–18 项检查本地各处理步骤的输出。临时测试已移除，上述命令只运行仓库内已有检查。下文的验收条件供后续补充回归测试使用。

### 11 混合输出丢失工具调用

**P0 · Chat / Messages 的响应回转。** [已有模拟上游用例](../relay/gpt6_compat_test.go#L112)覆盖仅包含函数调用的响应。如果模型先描述准备执行的操作，再发出调用，客户端可能只看到说明文字并结束本轮。

**复现**：让模拟上游在一次非流式 Responses 响应中返回以下两个输出项。

```json
{
  "model": "gpt-6.3-astra",
  "status": "completed",
  "output": [
    {"type": "message", "role": "assistant", "content": [{"type": "output_text", "text": "calling ping"}]},
    {"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": "ping", "arguments": "{}"}
  ],
  "usage": {"input_tokens": 100, "output_tokens": 5, "total_tokens": 105}
}
```

流式用例按顺序发送 `response.output_text.delta`（内容为 `calling ping`）、`response.output_item.done`（携带上面的函数调用）、`response.completed` 和 `[DONE]`。两条 Chat 路径都只返回了文本，未出现 `call_1`，结束原因为 `stop`。

| 位置 | 根因与修复要点 |
| --- | --- |
| [非流式转换](../service/openaicompat/responses_to_chat.go#L45) | 仅在文本为空时收集函数调用，且[写入调用时清空文本](../service/openaicompat/responses_to_chat.go#L78)。两处应一起调整，让 `content` 和 `tool_calls` 同时存在 |
| [流式工具增量](../relay/channel/openai/chat_via_responses.go#L233) | 只要文本缓冲区非空就跳过工具增量。[正常完成](../relay/channel/openai/chat_via_responses.go#L487)和[流结束兜底](../relay/channel/openai/chat_via_responses.go#L532)也要求文本为空才返回 `tool_calls` |
| [Claude 非流式回转](../service/convert.go#L625) | 按结束原因二选一输出工具或文本。修复 Chat 后还需同时生成 `text` 和 `tool_use` 内容块，防止文字再次丢失 |

**验收**：覆盖仅文本、仅工具、先文本后工具、先工具后文本、并行两个工具。Chat 保留文本与每个调用的 ID、名称和完整参数，有调用时以 `tool_calls` 结束。Claude 保留对应的内容块并以 `tool_use` 结束。流式用例还需拼接参数增量，确认完成事件没有重复追加参数，下一轮工具结果仍关联到 `call_1`。

### 12 缓存写入用量丢失

**P0 · 响应用量与结算。** [原生 Responses](../relay/channel/openai/relay_responses.go#L54) 会传递缓存写入量。自动转到 Responses 后，[非流式](../service/openaicompat/responses_to_chat.go#L32)与[流式](../relay/channel/openai/chat_via_responses.go#L467)只复制缓存读取、图片和音频计数。两条路径都把下例中的 40 个写入 token 变成了 0，缓存读取仍为 4。

**复现**：将以下对象作为非流式响应的 `usage`，或流式 `response.completed` 事件的 `response.usage`。单独返回函数调用也能复现，无需触发第 11 项。

```json
{
  "input_tokens": 100,
  "output_tokens": 5,
  "total_tokens": 105,
  "input_tokens_details": {"cached_tokens": 4, "cache_write_tokens": 40}
}
```

**结算对照**：使用项目的 [calculateTextQuotaSummary](../service/text_quota.go#L367)，模型和分组倍率均为 1，输出倍率为 2，缓存读取倍率为 0.1，写入倍率为 1.25。先传入非流式转换得到的用量，再仅恢复 `PromptTokensDetails.CacheWriteTokens` 并重新计算。

| 用量来源 | 普通输入 | 缓存读取 | 缓存写入 | 输出 | 取整后的额度 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 第二轮修复前的转换结果 | 100 − 4 = 96 | 4 × 0.1 | 0 | 5 × 2 | 106.4 → **106** |
| 恢复写入计数后 | 100 − 4 − 40 = 56 | 4 × 0.1 | 40 × 1.25 | 5 × 2 | 116.4 → **116** |

本例差额为 10 个额度单位。总 token 数仍是 105，错误来自 40 个写入 token 被当作普通输入计算。实际差额取决于上游用量和站点价格。此处没有对生产账单、按次价格或阶梯表达式做金额推断，也无需改变第 10 项的定价决定。

**建议与验收**：两条回转路径均应把 `cache_write_tokens` 和兼容字段 `cached_creation_tokens` 传递到 `PromptTokensDetails`，复用 [CacheCreationTokensTotal](../dto/openai_response.go#L272) 的取大、去重规则。[结算入口](../service/text_quota.go#L397)和[写入价格计算](../service/text_quota.go#L451)已有对应处理。将[现有结算测试](../service/text_quota_test.go#L283)扩展到经过协议转换的用量，分别覆盖仅原生字段、仅兼容字段、两者并存和无写入。对上例检查流式和非流式都保留 40 个写入 token，普通倍率结算为 116，消费日志与结算一致。

### 13 高级自定义渠道被提前拒绝

**P1 · 新路由判断引入的回归。** 给高级自定义渠道配置有效的上游地址，并在 `advanced_custom` 中设置以下[路由](../dto/channel_settings.go#L76)。保持全局转换策略关闭，使用第 01 项的 Chat 工具请求。

```json
{
  "advanced_routes": [{
    "incoming_path": "/v1/chat/completions",
    "upstream_path": "/v1/responses",
    "converter": "openai_chat_completions_to_openai_responses"
  }]
}
```

直接调用[高级自定义适配器](../relay/channel/advancedcustom/adaptor.go#L58)，可得到 `OpenAIResponsesRequest`。它也有对应的[流式与非流式响应处理](../relay/channel/advancedcustom/adaptor.go#L219)。但 [Chat 入口](../relay/compatible_handler.go#L82) 先调用 [shouldRouteChatToResponses](../relay/chat_completions_via_responses.go#L34)，后者按渠道类型判断，返回 400 和 `SkipRetry`，配置的转换器没有执行机会。

**建议与验收**：根据入站路径匹配到的实际转换器判断能力。已配置 Chat 转 Responses 时，由高级自定义适配器负责转换和回转，确保只转换一次并保留自定义路径与认证设置。不要直接把整个渠道类型加入自动路由名单。分别测试已配置转换、仅支持 Chat、全局策略同时命中三种情况。有效配置只发一次上游请求，纯 Chat 渠道明确拒绝且不请求上游。

### 14 参数覆盖后校验和日志失效

**P1 · 非透传请求的处理顺序。** 用普通 OpenAI 渠道发送以下 `/v1/responses` 请求。

```json
{"model":"gpt-6.3-astra","input":"hi","reasoning":{"effort":"high"}}
```

再配置以下渠道参数覆盖。

```json
{"reasoning":{"effort":"none"},"temperature":0.8}
```

本地依次执行适配器和参数覆盖后，最终 JSON 包含 `reasoning.effort="none"` 和 `temperature=0.8`，没有返回校验错误，`RelayInfo.ReasoningEffort` 仍为 `high`。当前顺序使管理员配置可以重新引入已清理字段，也会造成日志与出站请求不一致。

| 路径 | 处理顺序及影响 |
| --- | --- |
| [原生 Responses](../relay/responses_handler.go#L98) | 适配器先校验和记录档位，[渠道覆盖](../relay/responses_handler.go#L114)随后执行。本例在此路径复现 |
| [普通 Chat](../relay/compatible_handler.go#L119) | 同样在转换后[应用覆盖](../relay/compatible_handler.go#L178)，有相同风险 |
| [Chat 转 Responses](../relay/chat_completions_via_responses.go#L116) | 先覆盖 Chat 字段，再转换并校验。但[路由选择](../relay/compatible_handler.go#L78)发生得更早，覆盖模型、工具或 Sol / Luna 的推理档位时应复查最终路径 |

**建议与验收**：保留管理员覆盖能力，明确覆盖后的最终校验规则。对仍需执行兼容规则的请求，以最终模型、工具和档位决定路由及采样限制，再同步日志。上例应在本地拒绝且不重试。另测合法的 `high` 改为 `max`，确认实际请求和日志均为 `max`。若明确允许某个渠道强制发送特殊参数，日志也应反映实际值。此项不改变第 09 项的透传决定。

### 15 转换丢失请求字段

**P1 · Chat 转 Responses。** 在测试渠道启用 [`allow_service_tier` 和 `allow_safety_identifier`](../dto/channel_settings.go#L37)，保持请求体透传关闭。向 `/v1/chat/completions` 发送以下请求。

```json
{
  "model": "gpt-6.3-astra",
  "messages": [{"role": "user", "content": "hi"}],
  "tools": [{
    "type": "function",
    "function": {
      "name": "ping",
      "strict": true,
      "parameters": {"type": "object", "properties": {}, "additionalProperties": false}
    }
  }],
  "service_tier": "priority",
  "prompt_cache_key": "key",
  "prompt_cache_retention": "24h",
  "safety_identifier": "user1"
}
```

转换后仍有 `tools` 和 `input`，下表五个字段均未出现在 Responses 请求中。前一项在解析 Chat 请求时就已丢失，其余四项在构造 Responses 请求时丢失。

| 输入 | 建议的 Responses 输出 | 检查位置 |
| --- | --- | --- |
| `tools[].function.strict` | `tools[].strict`，区分未指定、显式 `true` 和显式 `false` | [FunctionRequest](../dto/openai_request.go#L246)缺少对应字段，[工具转换](../service/openaicompat/chat_to_responses.go#L296)也未复制 |
| `service_tier` | 渠道允许时保留 `priority` | [目标 DTO](../dto/openai_request.go#L858)已有字段 |
| `prompt_cache_key` | 保留字符串 `key`，避免二次编码 | [源字段](../dto/openai_request.go#L76)是字符串，[目标字段](../dto/openai_request.go#L862)是原始 JSON |
| `prompt_cache_retention` | 保留 `"24h"` | [构造请求](../service/openaicompat/chat_to_responses.go#L378)时未赋值 |
| `safety_identifier` | 渠道允许时保留 `user1` | [目标 DTO](../dto/openai_request.go#L867)已有字段 |

**建议与验收**：为可选的 `strict` 使用 `*bool`，保持客户端显式的零值。分别测试上述两个渠道开关开启、关闭和只开启其中一个的组合，确保[原有字段过滤](../relay/common/relay_info.go#L797)仍生效。只在允许的路径上传递受控字段。检查最终出站 JSON，确认工具参数结构、缓存键与保留期限不因自动选路改变。

### 16 Messages 强制工具选择丢失

**P1 · Claude Messages 转 Chat 再转 Responses。** 经 OpenAI 渠道向 `/v1/messages` 发送以下请求。

```json
{
  "model": "gpt-6.3-astra",
  "max_tokens": 200,
  "messages": [{"role": "user", "content": "hi"}],
  "output_config": {"effort": "max"},
  "tools": [{"name": "ping", "input_schema": {"type": "object"}}],
  "tool_choice": {"type": "tool", "name": "ping"}
}
```

本地转换后 `reasoning.effort` 正确保留为 `max`，`tools` 中也有 `ping`，但 `tool_choice` 消失了。客户端原本要求必须调用指定工具，出站请求只表达了工具可用。[ClaudeToOpenAIRequest](../service/convert.go#L82) 遍历了工具定义，未映射选择规则。后续 [Chat 转 Responses](../service/openaicompat/chat_to_responses.go#L318) 已经拿不到原始选择。

| Claude 输入 | 建议的 Responses 输出 |
| --- | --- |
| `{"type":"auto"}` | `"tool_choice":"auto"` |
| `{"type":"any"}` | `"tool_choice":"required"` |
| `{"type":"none"}` | `"tool_choice":"none"` |
| `{"type":"tool","name":"ping"}` | `"tool_choice":{"type":"function","name":"ping"}` |
| 选择对象包含 `"disable_parallel_tool_use":true` | 额外设置 `"parallel_tool_calls":false` |

**验收**：覆盖未提供选择、自动选择、强制任一工具、强制指定工具、禁止调用和禁用并行。用两个工具验证指定名称不会被替换为第一个工具。检查显式 `false` 在序列化后仍存在。结合第 11 项核对工具调用 ID 可以在后续 `tool_result` 中复用。

### 17 Codex 重复注入系统提示词

**P2 · Chat 自动转 Codex Responses。** 将渠道的 `SystemPrompt` 设为 `channel-prompt`，打开 `SystemPromptOverride`，使用第 01 项不含系统消息的请求。实际得到的出站字段为：

```json
{"instructions":"channel-prompt\nchannel-prompt"}
```

[Chat 入口](../relay/compatible_handler.go#L87)先调用[系统提示词注入逻辑](../relay/chat_completions_via_responses.go#L54)，转换器随后将消息合并到 `instructions`。[Codex 适配器](../relay/channel/codex/adaptor.go#L59)在覆盖开关开启时又把同一段提示词前置一次。这会增加输入长度，并改变缓存前缀。

**建议与验收**：让一个处理阶段负责注入渠道提示词，避免通过字符串去重误删用户有意重复的内容。对照测试原生 Codex Responses、Chat 自动转换和 Messages 自动转换，覆盖开关开启与关闭、无原始指令、已有 `system`、已有 `developer` 的组合。本例期望 `instructions` 仅含一次 `channel-prompt`，原生 Codex 缺少指令时仍应满足已有的空字符串约定。

### 18 下划线推理后缀未解析

**P2 · 模型名称识别与参数提取不一致。** [能力识别](../dto/gpt6.go#L19)将下划线转换为连字符，[规范模型名](../dto/gpt6.go#L76)也能识别档位。但[后缀解析](../setting/reasoning/suffix.go#L30)先在原始名称中寻找 `-high`、`-none`、`-max` 等后缀，因此不会命中 `_NONE` 或 `_MAX`。

| 输入模型名 | 本地观察 | 建议验收结果 |
| --- | --- | --- |
| `GPT_6.3_ASTRA_MAX` | 能识别为 Astra，转换后仍保留完整名称，未填入档位 | 提取 `max`，仅移除已识别的推理后缀 |
| `GPT_6.3_ASTRA_NONE` | 能识别为 Astra，未提取 `none`，适配器未返回错误 | 未显式指定其他档位时按 Astra 规则返回 400 和 `SkipRetry` |
| `openai/gpt-6.3-astra-max` | 现有连字符路径能拆分后缀 | 保留供应商前缀及原有行为 |

**建议与验收**：能力判断和后缀提取使用一致的分隔符与大小写规则，只为已知模型解释别名。保留渠道约定的前缀、部署名和日期快照。测试混合大小写、日期快照加下划线后缀、显式档位与后缀冲突，以及 `gpt-60-custom-max`、`gpt-5.1-codex-max`、`qwen-max` 等反例。此处只处理已选渠道的协议转换，不增加基础模型的权限、选渠或计价回退。

### 建议的修复顺序

1. **先处理 11、12**。用同一个模拟上游响应同时断言工具调用、结束原因、缓存用量和结算结果，分别跑流式与非流式。
2. **再处理 13–16**。从请求入口检查实际路由、出站字段、上游调用次数与日志，特别关注高级自定义渠道、参数覆盖及字段开关。
3. **最后处理 17、18**。确认提示词只注入一次，别名与标准名称的推理行为一致，保留第 09、10 项既有决策。

### 第二轮问题修复记录（11–18）

* **11 · 混合输出同时保留文本与工具调用**：
  - [service/openaicompat/responses_to_chat.go](../service/openaicompat/responses_to_chat.go)：移除非流式收集 `function_call` 时的 `text == ""` 限制，不再在写入 `tool_calls` 时清空 `msg.Content`。
  - [relay/channel/openai/chat_via_responses.go](../relay/channel/openai/chat_via_responses.go)：流式 `sendToolCallDelta` 与 `finish_reason` 判定不再因已有文本输出而跳过工具调用，同时避免 `response.output_item.done` 在增量已完整发送后重复下发空工具块。
  - [service/convert.go](../service/convert.go)：`ResponseOpenAI2Claude` 在存在 `tool_calls` 且含文本时同时输出 `text` 和 `tool_use` 内容块，结束原因保持 `tool_use`。
* **12 · 透传缓存写入用量**：
  - [service/openaicompat/responses_to_chat.go](../service/openaicompat/responses_to_chat.go)、[relay/channel/openai/chat_via_responses.go](../relay/channel/openai/chat_via_responses.go)、[relay/channel/openai/relay_responses.go](../relay/channel/openai/relay_responses.go) 及 [relay/channel/openai/relay_responses_compact.go](../relay/channel/openai/relay_responses_compact.go) 统一传递 `CacheWriteTokens` 与兼容字段 `CachedCreationTokens`，配合 `CacheCreationTokensTotal()` 正确计费，已在 [service/text_quota_test.go](../service/text_quota_test.go) 覆盖转换后用量的普通倍率结算（116 额度）。
* **13 · 高级自定义渠道按实际路由转换器判断能力**：
  - [relay/chat_completions_via_responses.go](../relay/chat_completions_via_responses.go)：当 `ChannelTypeAdvancedCustom` 的入站路径已配置 `openai_chat_completions_to_openai_responses` 时，直接交由高级自定义适配器单次转换（避免提前报 400 或与全局策略双重转换）。全局策略关闭时，仅支持 Chat 的路由返回 400 + `SkipRetry`，策略命中时见第 23 项。
  - [relay/channel/advancedcustom/adaptor.go](../relay/channel/advancedcustom/adaptor.go)：`ChatCompletionsRequestToResponsesRequest` 后继续经过 `openaiAdaptor.ConvertOpenAIResponsesRequest` 应用 GPT-6 校验与采样清理。
* **14 · 参数覆盖后复检 GPT-6 规则并同步日志**：
  - [relay/chat_completions_via_responses.go](../relay/chat_completions_via_responses.go)、[relay/responses_handler.go](../relay/responses_handler.go) 与 [relay/compatible_handler.go](../relay/compatible_handler.go)：在普通 OpenAI Chat 和原生 Responses 路径的 `ApplyParamOverrideWithRelayInfo` 之后执行 GPT-6 档位校验（不兼容档位返回 400 + `SkipRetry`）、清理覆盖重新引入的采样字段，并同步更新 `RelayInfo.ReasoningEffort`。
* **15 · Chat 转 Responses 补齐 5 个请求字段**：
  - [dto/openai_request.go](../dto/openai_request.go) 为 `FunctionRequest` 新增 `Strict *bool`（区分未指定、显式 `true` 和显式 `false`）。
  - [service/openaicompat/chat_to_responses.go](../service/openaicompat/chat_to_responses.go) 补齐 `tools[].strict`、`service_tier`、`prompt_cache_key`（单次 JSON 编码）、`prompt_cache_retention` 与 `safety_identifier`，并继续受既有 `RemoveDisabledFields` 渠道开关约束。
* **16 · `/v1/messages` 透传 `tool_choice` 与 `disable_parallel_tool_use`**：
  - [service/convert.go](../service/convert.go) 将 Claude `tool_choice`（`auto` / `any`→`required` / `none` / `tool`→指定函数）及 `disable_parallel_tool_use: true`→`parallel_tool_calls: false` 完整映射到 OpenAI 请求并透传至 Responses。
* **17 · 消除 Codex 渠道重复注入系统提示词**：
  - [relay/compatible_handler.go](../relay/compatible_handler.go) 与 [relay/claude_handler.go](../relay/claude_handler.go) 在目标为 `ChannelTypeCodex` 时不再提前注入 `ChannelSetting.SystemPrompt`，统一交由 Codex 适配器写入 `instructions` 一次。
* **18 · 统一解析 GPT-6 下划线推理后缀**：
  - [setting/reasoning/suffix.go](../setting/reasoning/suffix.go) 对 GPT-5.6 / GPT-6 系列同时支持 `_` 与 `-` 分隔的推理后缀（如 `GPT_6.3_ASTRA_MAX`、`GPT_6.3_ASTRA_NONE`、`GPT_6.3_ASTRA_2026_12_11_MAX`），并继续排除 `gpt-60-custom_max`、`gpt-5.1-codex-max`、`qwen-max`、`custom_model_high`。

第二轮修复后，以下相关包检查与构建均通过。

```bash
go vet ./dto ./setting/reasoning ./relay/channel/openai ./relay/channel/codex ./relay/channel/advancedcustom ./service/openaicompat
go test -count=1 ./dto ./relay ./relay/channel/openai ./relay/channel/codex \
  ./relay/channel/advancedcustom ./setting/reasoning ./service/openaicompat \
  ./setting/ratio_setting ./relay/helper ./service
go build ./...
```

## 第三轮审查记录（fb38dc770）

### 第三轮验证范围

在仓库根目录执行以下检查，10 个相关包测试、列出的包的静态检查、全仓构建和本次提交的空白检查均通过。

```bash
go test -count=1 ./dto ./relay ./relay/channel/openai ./relay/channel/codex \
  ./relay/channel/advancedcustom ./setting/reasoning ./service/openaicompat \
  ./setting/ratio_setting ./relay/helper ./service
go vet ./dto ./setting/reasoning ./relay/channel/openai ./relay/channel/codex \
  ./relay/channel/advancedcustom ./service/openaicompat ./relay
go build ./...
git diff --check HEAD^ HEAD
```

另用 Go `-overlay` 临时加载以下用例。临时文件已移除，上述命令不会运行第 19–28 项的额外断言。复现时按场景选择检查位置。

- **响应与用量**。第 19、20 项把内存中的 SSE 交给实际流式处理器，分别检查客户端收到的事件和函数返回给结算层的 `dto.Usage`。第 20、24、26 项另用 JSON 调用非流式转换器。未请求真实上游，未读取生产配置或账单。
- **出站与错误**。第 21–23、25、27、28 项通过 `TextHelper`、`ClaudeHelper` 或 `ResponsesHelper` 进入转发流程，使用 `httptest.Server` 记录路径、请求体及调用次数。模拟服务器收到请求后固定返回带 `capture` 标记的 400，便于在结算前结束。只有**上游调用次数为 0** 且本地返回相应错误时，才能判定已在网关拦截。文中的日志档位指转发时的 `RelayInfo.ReasoningEffort`。
- **默认配置**。除特别说明外，使用 OpenAI 渠道和 `gpt-6.3-astra`，关闭全局与渠道请求体透传，关闭全局 Chat 转 Responses 策略，清空模型映射和参数覆盖。每组用例单独设置所需配置。下文的验收条件包含建议新增的回归场景。

### 19 Messages 流式工具调用缺少结束事件

**P0 · 关联第 11 项。** 以 `/v1/messages` 的流式格式接收 Responses 回转结果。沿用[第 16 项](#16-messages-强制工具选择丢失)的工具定义并启用 `stream: true`。向 [Responses 转 Chat 流式处理器](../relay/channel/openai/chat_via_responses.go#L93)提供以下 SSE，设置 `RelayFormatClaude`。

```text
data: {"type":"response.output_text.delta","delta":"calling ping"}

data: {"type":"response.output_item.done","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ping","arguments":"{}"}}

data: {"type":"response.completed","response":{"id":"resp_s1","model":"gpt-6.3-astra","status":"completed","usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40}}}}

data: [DONE]
```

客户端实际收到以下事件。索引 0 的文字块已关闭，索引 1 的工具块在参数发完后直接断流。

```text
message_start
content_block_start  index=0  text
content_block_delta  index=0  text_delta="calling ping"
content_block_stop   index=0
content_block_start  index=1  tool_use id=call_1 name=ping
content_block_delta  index=1  input_json_delta="{}"
```

**原因与影响**

[完成分支](../relay/channel/openai/chat_via_responses.go#L483)把用量放入 `ClaudeConvertInfo.Usage`，随后[生成的结束 chunk](../relay/helper/common.go#L186)只带结束原因。[Claude 转换器](../service/convert.go#L502)在当前 chunk 没有用量时读取缓存，随即无条件返回。[独立的用量 chunk](../relay/channel/openai/chat_via_responses.go#L541)只发给 OpenAI 客户端。依赖结束事件的 Messages 客户端可能无法确认工具参数已完整，且收不到最终用量。

**修复与验收**

在 Responses 回转到 Claude 时给最终 chunk 附上已知用量，或在缓存已有用量时完成收尾。保留原生 Chat 上游先发结束原因、稍后单发用量的处理能力。对上例逐条断言以下事件各出现一次且顺序正确。

1. `content_block_stop` 关闭索引 1。
2. `message_delta` 包含 `delta.stop_reason="tool_use"` 和最终用量，缓存字段另见第 26 项。
3. `message_stop` 结束消息，后续不再重复发送结束事件。

另测仅文本、仅工具、并行两个工具以及分片参数。每个已打开的内容块均应恰好关闭一次，拼接得到的工具参数应与上游一致。

### 20 终止事件丢失用量及结束原因

**P0 · 关联第 12 项。** 上游已给出实际用量，网关仍可能使用本地估算，影响结算和客户端判断是否继续生成。

**复现步骤**

分别调用 [Chat 回转处理器](../relay/channel/openai/chat_via_responses.go#L444)和[原生 Responses 处理器](../relay/channel/openai/relay_responses.go#L95)。初始化分词器，将预估输入设为 24 tokens，Chat 开启用量返回。发送以下 SSE。

```text
data: {"type":"response.output_text.delta","delta":"calling ping"}

data: {"type":"response.incomplete","response":{"id":"resp_s1","model":"gpt-6.3-astra","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40}}}}

data: [DONE]
```

第二组将事件类型改为 `response.done`，状态改为 `completed`，删除 `incomplete_details`，其余用量不变。另以 `response.completed` 正常完成作为对照。`response.done` 是参考项目兼容的终止别名。

| 终止事件 | 上游总量 / 缓存写入 | Chat 内部总量 / 缓存写入 | 原生 Responses 内部总量 / 缓存写入 | Chat 结束原因 |
| --- | --- | --- | --- | --- |
| `response.incomplete` | 105 / 40 | 27 / 0 | 26 / 0 | 实际 `stop`，应为 `length` |
| `response.done` | 105 / 40 | 27 / 0 | 26 / 0 | `stop` |
| `response.completed` | 105 / 40 | 105 / 40 | 105 / 40 | 正常完成，含工具时为 `tool_calls` |

原生 Responses 会先转发原始事件，客户端仍可看到上游的 40 个写入 tokens。表中原生列记录的是处理器返回的内部用量。27 和 26 来自本例的预估输入与两条路径各自的输出估算，只反映此次测试，不代表固定扣费差额。

**原因**

两条流式路径仅在 `response.completed` 分支提取用量，其他终止事件分别进入 [Chat 估算](../relay/channel/openai/chat_via_responses.go#L519)和[原生估算](../relay/channel/openai/relay_responses.go#L137)。将 `response.incomplete` 的 `response` 对象补上含 `calling ping` 的 `output` 后，单独交给[非流式转换器](../service/openaicompat/responses_to_chat.go#L71)，用量保留，但结束原因仍为 `stop`。参考版本在[流式事件分派](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/responses_to_chatcompletions.go#L206)和[非流式结束原因映射](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/responses_to_chatcompletions.go#L118)中分别处理这些情况。

**修复与验收**

统一提取终止事件中的用量，只有缺少可用数据时才估算。对所有三组都断言输入 100、输出 5、总量 105、缓存读取 4、写入 40。流式和非流式均将 `max_output_tokens` 映射为 `length`、`content_filter` 映射为 `content_filter`。正常完成仍区分 `stop` 和 `tool_calls`。额外验证重复的终止事件不会重复结束、重复累计用量，Chat 回转中的 `response.failed` 仍按错误处理，其他失败路径见第 31 项。

### 21 覆盖后按错误协议校验或漏检

**P1 · 关联第 13、14 项。** 将原始档位设为 `high`，分别执行以下三组。高级自定义渠道采用[第 13 项的显式转换路由](#13-高级自定义渠道被提前拒绝)。下列 Chat 请求也用于第 23、25 项。

```json
{
  "model": "gpt-6.3-astra",
  "reasoning_effort": "high",
  "messages": [{"role": "user", "content": "hi"}],
  "tools": [
    {"type": "function", "function": {"name": "ping", "parameters": {"type": "object"}}}
  ]
}
```

Messages 用下面的无工具请求，避免触发自动转换。

```json
{
  "model": "gpt-6.3-astra",
  "max_tokens": 200,
  "messages": [{"role": "user", "content": "hi"}],
  "output_config": {"effort": "high"}
}
```

| 入口及目标 | 渠道参数覆盖 | 本地结果 |
| --- | --- | --- |
| 普通 OpenAI 原生 Responses，沿用第 14 项输入 | `{"reasoning":{"effort":"none"}}` | 本地返回 400 和 `SkipRetry`，上游调用 0 次 |
| 高级自定义 Chat → Responses | `{"reasoning":{"effort":"none"}}` | `/v1/responses` 收到 `reasoning.effort="none"`，日志为 `high` |
| Messages → OpenAI Chat | `{"reasoning_effort":"none","temperature":0.8}` | `/v1/chat/completions` 收到 `none` 和 `temperature=0.8`，日志为 `high` |

**原因**

[高级自定义适配器](../relay/channel/advancedcustom/adaptor.go#L58)已返回 Responses 请求体，[Chat 入口](../relay/compatible_handler.go#L183)在覆盖后仍调用只读取顶层 `reasoning_effort` 的校验函数，忽略嵌套的 `reasoning.effort`。[Messages 直转路径](../relay/claude_handler.go#L192)覆盖完成后直接构造出站请求体。

**修复与验收**

按实际出站协议选择复检逻辑，避免对原生 Claude 或其他供应商请求误套 OpenAI 规则。让以上三组不支持的档位全部在本地返回 400 和 `SkipRetry`，上游调用为 0。改用合法的 `max` 并重新加入 `temperature` 后，应只请求一次，最终档位和日志均为 `max`，不兼容的采样字段已移除。

### 22 覆盖改变档位后仍走原路由

**P1 · 关联第 01、14 项。** 使用普通 OpenAI 渠道，向 `/v1/chat/completions` 发送以下请求。

```json
{
  "model": "gpt-6-sol",
  "reasoning_effort": "none",
  "messages": [{"role": "user", "content": "hi"}],
  "tools": [
    {"type": "function", "function": {"name": "ping", "parameters": {"type": "object"}}}
  ]
}
```

配置渠道参数覆盖 `{"reasoning_effort":"high"}`。实际发往 `/v1/chat/completions` 的 JSON 同时包含 `messages`、`tools` 和 `reasoning_effort="high"`。按[项目的工具能力判断](../dto/gpt6.go#L141)，Sol 和 Luna 在此档位携带工具时需要 Responses。

[路由选择](../relay/compatible_handler.go#L78)读取覆盖前的 `none`，[参数覆盖和复检](../relay/compatible_handler.go#L182)改变了档位与日志，却没有更新路径。即使最终档位合法，请求体仍会送到不匹配的接口。

**修复与验收**

让路由判断使用覆盖后生效的模型、工具和档位。注意[自动转换分支](../relay/chat_completions_via_responses.go#L221)也会执行参数覆盖，调整顺序时避免重复执行追加、替换等操作。对 Sol 和 Luna 检查以下组合，并分别记录上游调用次数和实际 JSON。

| 最终条件 | 预期出站行为 |
| --- | --- |
| 带工具，`none` 被改成 `high` | 一次 `/v1/responses`，含 `input`、`tools`、`reasoning.effort="high"` |
| 带工具，档位保持 `none` | 全局策略关闭时继续走 Chat |
| 无工具，档位为 `high` | 不因档位单独触发工具路由 |
| 覆盖新增工具或改变模型 | 按最终能力重新判断，目标渠道不支持时在本地明确拒绝 |

### 23 全局策略与纯 Chat 路由冲突

**P1 · 关联第 13 项。** 在高级自定义渠道中配置以下 `advanced_custom`，上游只接收 Chat 请求。

```json
{
  "advanced_routes": [{
    "incoming_path": "/v1/chat/completions",
    "upstream_path": "/v1/chat/completions",
    "converter": "none"
  }]
}
```

将 `chat_completions_to_responses_policy` 设为 `{"enabled":true,"all_channels":true,"model_patterns":[".*"]}`。使用第 21 项的 Astra Chat 工具请求，不配置参数覆盖。实际请求路径仍为 `/v1/chat/completions`，模拟上游却收到以下 Responses 字段。

```json
{
  "model": "gpt-6.3-astra",
  "input": [{"content": "hi", "role": "user"}],
  "reasoning": {"effort": "high", "summary": "detailed"},
  "tools": [{"description": "", "name": "ping", "parameters": {"type": "object"}, "type": "function"}]
}
```

**原因**

[全局策略命中](../relay/chat_completions_via_responses.go#L43)后提前返回，跳过仅支持 Chat 的渠道能力检查。高级自定义适配器仍按[原始入站路径](../relay/channel/advancedcustom/adaptor.go#L294)匹配路由，因此地址与请求体分属两种协议。[已有测试](../relay/gpt6_compat_test.go#L145)验证纯 Chat 路由前关闭了全局策略。

**修复与验收**

选择转换路径前同时检查匹配的路由及其转换器。对必须使用 Responses 的 Astra 工具请求，建议按下表覆盖四种组合。使用模拟上游检查路径、请求体和调用次数，避免只断言路由函数返回值。

| 高级自定义路由 | 全局策略关闭 | 全局策略命中 |
| --- | --- | --- |
| 显式 Chat → Responses | 按配置转换一次 | 按配置转换一次，不重复转换 |
| 仅 Chat 且 `converter="none"` | 本地 400、`SkipRetry`、零上游调用 | 同样本地拒绝，禁止向 Chat 地址发送 Responses 请求体 |

### 24 Messages 多轮工具调用丢失历史文本

**P1 · 关联第 11、16 项。** 第一轮非流式回转已能同时返回 `text` 和 `tool_use`。第二轮将两者连同 `tool_result` 传回 `/v1/messages`，可用以下请求复现。

```json
{
  "model": "gpt-6.3-astra",
  "max_tokens": 200,
  "messages": [
    {"role": "user", "content": "hi"},
    {"role": "assistant", "content": [
      {"type": "text", "text": "calling ping"},
      {"type": "tool_use", "id": "call_1", "name": "ping", "input": {}}
    ]},
    {"role": "user", "content": [
      {"type": "tool_result", "tool_use_id": "call_1", "content": "pong"}
    ]}
  ],
  "tools": [{"name": "ping", "input_schema": {"type": "object"}}]
}
```

依次调用 `ClaudeToOpenAIRequest` 和 `ChatCompletionsRequestToResponsesRequest`，最终 `input` 如下。

```json
[
  {"content": "hi", "role": "user"},
  {"content": "", "role": "assistant"},
  {"arguments": "{}", "call_id": "call_1", "name": "ping", "type": "function_call"},
  {"call_id": "call_1", "output": "pong", "type": "function_call_output"}
]
```

[Messages 转 Chat](../service/convert.go#L237) 在检测到工具调用后跳过同一条消息中的文本内容。调用 ID 和工具结果仍然正确关联，但下一轮模型失去了助手对操作的说明。

**修复与验收**

允许助手内容和 `tool_calls` 同时存在。用第一轮实际返回的内容组成第二轮请求，检查最终输入保留 `calling ping`，并且 `call_1` 的名称、参数和 `pong` 均完整且只出现一次。补测纯工具、纯文本和两个工具分别返回结果的情况，避免把工具结果重复写入普通消息。

### 25 高级自定义转换丢失系统提示词

**P1 · 关联第 13、17 项。** 使用第 13 项的 Chat → Responses 路由和第 21 项的 Chat 工具请求。设置 `ChannelSetting.SystemPrompt="channel-prompt"`，保持 `SystemPromptOverride=false`，客户端只传用户消息，不配置参数覆盖。

**实际结果**

模拟上游收到的 `/v1/responses` 请求缺少 `instructions`，`input` 只有用户的 `hi`。渠道配置的指令没有生效。

[Chat 入口](../relay/compatible_handler.go#L123)在适配器转换后仅给 `*dto.GeneralOpenAIRequest` 注入提示词。高级自定义渠道此时已返回 `dto.OpenAIResponsesRequest`，所以跳过注入。[Chat 转 Responses](../service/openaicompat/chat_to_responses.go#L131)也已经完成了原始 `system` 和 `developer` 消息的收集。

**修复与验收**

为该转换路径指定一个负责注入的阶段，复用现有的提示词覆盖语义。没有原始指令时，`instructions` 应为 `channel-prompt`。已有客户端指令且覆盖关闭时保留原文，覆盖开启时只前置一次渠道提示词。分别测试 `system`、`developer` 和无指令请求，并复跑[第 17 项的 Codex 防重复测试](../relay/gpt6_compat_test.go#L505)。

### 26 Messages 客户端缓存写入量为零

**P2 · 关联第 12、19 项。** 将[第 11 项](#11-混合输出丢失工具调用)的非流式响应与[第 12 项](#12-缓存写入用量丢失)的 `usage` 合并，依次执行 Responses → Chat → Claude。只提供 `cache_write_tokens=40`，不提供兼容字段 `cached_creation_tokens`。

| 检查位置 | 实际值 | 验收值 |
| --- | ---: | ---: |
| Chat 内部 `PromptTokensDetails.CacheCreationTokensTotal()` | 40 | 40 |
| Claude `usage.cache_read_input_tokens` | 4 | 4 |
| Claude `usage.cache_creation_input_tokens` | 0 | 40 |

[结算入口](../service/text_quota.go#L397)已使用统一的写入计数。[Claude 用量构造](../service/convert.go#L266)在计算分时长用量和总写入量时仍只读取 `CachedCreationTokens`，导致仅提供原生字段时客户端显示为零。本例确认的是客户端用量偏差，未发现第 12 项正常完成时的内部结算再次少计。

**修复与验收**

在构造 Claude 用量时复用 [CacheCreationTokensTotal](../dto/openai_response.go#L272)，让总量和分时长处理使用同一个去重结果。分别验证仅原生字段、仅兼容字段、两个字段并存和无写入。两字段同时为 40 时只计 40。第 19 项修复后，同时检查流式最终 `message_delta.usage` 和非流式 `usage`。

### 27 覆盖复检的类型和字段边界

**P2 · 关联第 02、05、14 项。** 向普通 OpenAI 渠道的 `/v1/responses` 发送以下请求，每次只应用表中一组参数覆盖，观察实际出站 JSON 和 `RelayInfo.ReasoningEffort`。

```json
{"model":"gpt-6.3-astra","input":"hi","reasoning":{"effort":"high"}}
```

| 渠道参数覆盖 | 本地结果 | 原因及验收 |
| --- | --- | --- |
| `{"reasoning":{"effort":"none"},"temperature":"0.8"}` | 字符串类型的温度和非法档位一起送到上游，日志仍为 `high` | [反序列化失败](../relay/chat_completions_via_responses.go#L76)后原样放行。应报告明确的覆盖配置错误或独立验证关键字段，确保本例不请求上游 |
| `{"logprobs":true}` | 最终档位为 `high`，请求仍带 `logprobs:true` | [清理列表](../relay/chat_completions_via_responses.go#L93)只含 `temperature`、`top_p`、`top_logprobs`。补齐不兼容字段，同时保留其他合法扩展 |
| `{"reasoning":{}}` | 上游收到空对象，日志仍为 `high` | [日志回写](../relay/chat_completions_via_responses.go#L118)要求新值非空。应按最终有效档位更新，确认没有其他来源时清除旧值 |

第一组可与第 21 项的普通 Responses 对照，只增加一个类型错误的字段就改变了本地拦截结果。[Chat 复检](../relay/chat_completions_via_responses.go#L124)也有解析失败放行、仅非空才回写的分支，建议同步补测。清空顶层档位时，若仍存在有效 `configuration_update` 或持久推理配置，应按[有效档位解析规则](../dto/gpt6.go#L247)记录结果。保留第 09 项的透传决定。

### 28 高级自定义转换错误码不一致

**P2 · 关联第 01、13 项。** 分别通过普通 OpenAI 自动转换路径和第 13 项的高级自定义显式转换路径，向 `/v1/chat/completions` 发送相同的旧式函数请求。

```json
{
  "model": "gpt-6.3-astra",
  "messages": [{"role": "user", "content": "hi"}],
  "functions": [{"name": "ping", "parameters": {"type": "object"}}]
}
```

两条路径都在本地拒绝旧式字段，均未请求上游。普通路径返回 HTTP 400，高级自定义路径返回 HTTP 500，错误信息为 `legacy functions/function_call are not supported in responses compatibility mode; use tools instead`。相同的客户端输入错误会被识别为不同类型的故障。

[转换器](../service/openaicompat/chat_to_responses.go#L83)返回普通错误。[自动转换分支](../relay/chat_completions_via_responses.go#L233)显式包装为 400，[高级自定义适配器](../relay/channel/advancedcustom/adaptor.go#L62)直接返回后，[Chat 入口](../relay/compatible_handler.go#L123)使用[默认状态码为 500 的错误包装](../types/error.go#L244)。

**修复与验收**

将明确不支持的请求参数统一映射为 HTTP 400、`invalid_request` 和 `SkipRetry`，保留可读的迁移提示。对两条路径分别验证旧式 `functions`、`function_call` 和 `n > 1`，检查上游调用次数为 0。合法的 `tools` 请求应仍可正常转换，渠道配置错误和内部故障保留各自的错误分类。

### 第三轮建议修复顺序

1. **先修 19、20，联测 26**。同一组模拟响应同时断言客户端的完整事件序列、结束原因、返回给结算层的用量及客户端用量。保留第 12 项的 116 额度用例作为正常完成的对照。
2. **再修 21–23、25、27、28**。从请求入口检查覆盖后的模型、工具、档位和命中的实际路由。断言上游地址、请求体、调用次数、日志值及拒绝时的状态码，覆盖全局策略开关两种状态。
3. **用 24 验证多轮对话**。把首轮真实转换结果作为下一轮历史，检查助手文本、工具 ID、完整参数和工具结果均能保留。

### 第三轮问题修复记录（19–28）

* **19 · Messages 流式工具调用完整收尾**：
  - [service/convert.go](../service/convert.go)：`StreamResponseOpenAI2Claude` 在收到 `finish_reason` 时，仅当 `openAIResponse.Usage` 与 `info.ClaudeConvertInfo.Usage` 均为空时才延后收尾；已有用量时立即执行 `stopOpenBlocks()`、`message_delta` 和 `message_stop`（不破坏原生 Chat 上游先发结束原因后发单独用量 chunk 的行为）。
  - [relay/channel/openai/chat_via_responses.go](../relay/channel/openai/chat_via_responses.go)：回转到 Claude 时在结束 chunk 上同时附带 `stop.Usage = usage`，确保 `content_block_stop`（索引 0、1 均关闭）、`message_delta`（含 `stop_reason="tool_use"` 与完整用量）和 `message_stop` 恰好各发送一次。
* **20 · 终止事件（`response.incomplete` / `response.done`）统一提取用量与结束原因**：
  - [dto/openai_response.go](../dto/openai_response.go)：`IncompleteDetails` 补齐官方 `reason` 字段并新增 `IncompleteReason()` 辅助方法。
  - [relay/channel/openai/chat_via_responses.go](../relay/channel/openai/chat_via_responses.go)、[relay/channel/openai/relay_responses.go](../relay/channel/openai/relay_responses.go) 与 [service/openaicompat/responses_to_chat.go](../service/openaicompat/responses_to_chat.go)：统一在 `response.completed`、`response.incomplete`、`response.done` 提取实际用量（含 `cached_tokens` / `cache_write_tokens` / `cached_creation_tokens`，首帧缺少有效用量的情况见第 29 项），并将 `max_output_tokens` 映射为 `length`、`content_filter` 映射为 `content_filter`；Chat 回转中的 `response.failed` 仍按错误处理，其他失败路径见第 31 项。
* **21 · 参数覆盖后按实际出站协议复检**：
  - [relay/compatible_handler.go](../relay/compatible_handler.go) 与 [relay/claude_handler.go](../relay/claude_handler.go) 按 `convertedRequest` 的实际协议类型分派 `finalizeGPT6ResponsesJSONAfterOverride` 或 `finalizeGPT6ChatJSONAfterOverride`（原生 Claude 等非 OpenAI 请求不误触发）。高级自定义 Chat→Responses 与 Messages→OpenAI Chat 的非法覆盖均返回 HTTP 400 + `SkipRetry` 且 0 次上游调用。
* **22 · 覆盖改变模型/工具/档位后重新路由且不重复应用覆盖**：
  - [relay/chat_completions_via_responses.go](../relay/chat_completions_via_responses.go) 新增路由预览 `previewChatRoutingAfterOverride`，在 [relay/compatible_handler.go](../relay/compatible_handler.go) 路由阶段读取覆盖后的有效模型、工具与 `reasoning_effort` 重新判断路径，预览和正式出站分别计算 `ParamOverride`，运行时请求头副作用见第 34 项；`gpt-6-sol` 带工具从 `none` 覆盖为 `high` 时正确一次路由到 `/v1/responses`。
* **23 · 解决全局策略与高级自定义纯 Chat 路由冲突**：
  - [relay/chat_completions_via_responses.go](../relay/chat_completions_via_responses.go)：在全局策略判断之前先处理 `ChannelTypeAdvancedCustom`——显式配置 Chat→Responses 时交由适配器单次转换；纯 Chat 路由遇到必须使用 Responses 的 GPT-6 工具请求时，无论全局策略是否开启均直接返回 400 + `SkipRetry`（0 次上游调用），禁止向 Chat 地址发送 Responses 请求体。
* **24 · Messages 多轮工具调用保留助手历史文本**：
  - [service/convert.go](../service/convert.go)：`ClaudeToOpenAIRequest` 不再因存在 `tool_calls` 而跳过同一条助手消息中的文本内容（纯文本块合并为字符串内容，含非文本媒体时保留数组），多轮回传时 `calling ping`、`function_call` 与 `function_call_output` 均完整保留。
* **25 · 高级自定义 Chat→Responses 正确注入渠道系统提示词**：
  - [relay/compatible_handler.go](../relay/compatible_handler.go) 在 `advancedCustomHandlesChatToResponses` 路径转换前调用 `applySystemPromptIfNeeded`，同时修复 [relay/chat_completions_via_responses.go](../relay/chat_completions_via_responses.go) 中系统消息检测使其同时识别 `system` 与 `developer` 角色，完整遵守 `SystemPromptOverride` 语义且不影响 Codex 防重复注入。
* **26 · Messages 客户端用量复用去重后的缓存写入总量**：
  - [service/convert.go](../service/convert.go)：`buildClaudeUsageFromOpenAIUsage` 改用 `oaiUsage.PromptTokensDetails.CacheCreationTokensTotal()`，流式 `message_delta.usage` 与非流式 `usage` 在仅返回原生 `cache_write_tokens` 或与兼容字段并存时均准确返回去重后的 `cache_creation_input_tokens`。
* **27 · 修复覆盖复检的类型错误绕过、`logprobs` 残留与日志清空**：
  - [relay/chat_completions_via_responses.go](../relay/chat_completions_via_responses.go)：`finalizeGPT6ResponsesJSONAfterOverride` 与 `finalizeGPT6ChatJSONAfterOverride` 改为先按 `map[string]json.RawMessage` 逐字段解析 `model`/`reasoning`/`input`/`reasoning_effort`，避免非目标字段类型错误（如 `"temperature":"0.8"`）跳过档位校验；Responses 清理列表补齐 `logprobs`；当覆盖清空顶层档位且无有效 `configuration_update` 或持久推理配置时，同步清空 `RelayInfo.ReasoningEffort`。
* **28 · 统一 Chat 转 Responses 不支持参数的 400 错误码**：
  - [service/openaicompat/chat_to_responses.go](../service/openaicompat/chat_to_responses.go)：对旧式 `functions`、`function_call` 与 `n > 1` 直接返回带 HTTP 400、`ErrorCodeInvalidRequest` 与 `SkipRetry` 的 `NewAPIError`，使普通自动转换路径与高级自定义显式转换路径返回完全一致的 400 客户端错误。

第三轮回归测试新增 [relay/gpt6_round3_test.go](../relay/gpt6_round3_test.go)、[service/convert_gpt6_test.go](../service/convert_gpt6_test.go) 并扩展 [service/openaicompat/chat_to_responses_test.go](../service/openaicompat/chat_to_responses_test.go)，以下命令全部通过：

```bash
go vet ./dto ./setting/reasoning ./relay/channel/openai ./relay/channel/codex \
  ./relay/channel/advancedcustom ./service/openaicompat ./service
go test -count=1 ./dto ./relay ./relay/channel/openai ./relay/channel/codex \
  ./relay/channel/advancedcustom ./setting/reasoning ./service/openaicompat \
  ./setting/ratio_setting ./relay/helper ./service
go build ./...
git diff --check
```

## 第四轮审查记录（4df370af）

### 第四轮验证范围

本轮检查 `fb38dc770..4df370af` 的生产代码、测试和第三轮修复记录。复跑仓库已有检查，以下命令均通过。测试范围为 10 个相关包，构建范围为全仓。

```bash
go test -count=1 ./dto ./relay ./relay/channel/openai ./relay/channel/codex \
  ./relay/channel/advancedcustom ./setting/reasoning ./service/openaicompat \
  ./setting/ratio_setting ./relay/helper ./service
go vet ./dto ./setting/reasoning ./relay/channel/openai ./relay/channel/codex \
  ./relay/channel/advancedcustom ./service/openaicompat ./service ./relay
go build ./...
git diff --check HEAD^ HEAD
```

另用 Go `-overlay` 在 `relay` 和 `service` 包临时加载用例，检查真实处理器输出、模拟上游收到的路径和请求体、上下文字段及普通倍率结算。临时用例未加入仓库。下文区分实测结果与建议补测的场景。未请求真实上游，未读取生产账单。部分用例模拟参考项目兼容的事件或字段变体，其线上出现频率未知。

- **流式用例**沿用[第 20 项](#20-终止事件丢失用量及结束原因)的测试环境。初始化分词器，预估输入为 24 tokens，Chat 开启用量返回。每个 JSON 事件各占一个 SSE `data:` 帧，帧间空一行，末尾发送 `data: [DONE]`。原生 Responses 的内部用量指处理器返回给结算层的对象。
- **请求用例**沿用[第三轮验证范围](#第三轮验证范围)。禁用透传、全局转换策略和模型映射，默认使用普通 OpenAI 渠道。模拟上游记录实际请求后固定返回 `400 capture`，据此区分上游已收到请求和网关本地拒绝。
- **对照结果**。原第 19 项的文本后接工具能正确结束。首个终止事件带完整 `response.usage` 时，第 20 项的用量和截断原因正确。普通 Chat 的无条件档位覆盖能重新路由。第 23–25、28 项原有回归用例通过。

### 29 终止事件先到而用量后到时仍使用估算

**P0 · 关联第 19、20 项。** 对同一段输出，真实用量能否进入结算取决于第一个终止帧中 `usage` 的位置和内容。先用以下三帧复现。

```text
data: {"type":"response.output_text.delta","delta":"calling ping"}

data: {"type":"response.done","response":{"status":"completed"}}

data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40}}}}

data: [DONE]
```

第二组在第二帧的 `response` 对象中添加 `"usage":{}`，其余帧不变。第三组只发一个 `response.done` 终止帧，将上例完整的 `usage` 放在事件顶层，与 `response` 同级。下表每格为处理器返回的总 tokens / 缓存写入 tokens。

| 终止事件组合 | Chat 回转 | 原生 Responses |
| --- | ---: | ---: |
| 首帧已有完整 `response.usage`，后续帧给出不同数值，仓库[已有用例](../relay/gpt6_round3_test.go#L149) | 105 / 40 | 105 / 40 |
| 首帧无 `usage`，第二帧补全 | 27 / 0 | 105 / 40 |
| 首帧 `response.usage={}`，第二帧补全 | 27 / 0 | 26 / 0 |
| 单帧仅含事件顶层 `usage` | 27 / 0 | 26 / 0 |

空对象后补全的场景下，Messages 的 `message_delta.usage` 输入、输出和缓存均为 0，消息已关闭，内部最终估算为 27。原生 Responses 直接转发原始帧，客户端能看到第二帧，内部仍可能丢失这份用量。

**原因**。Chat 用 [`!sentStop`](../relay/channel/openai/chat_via_responses.go#L452) 限制读取用量，首帧发送结束原因后就不再读取后续数据。原生路径[遇到非空指针即标为已采集](../relay/channel/openai/relay_responses.go#L98)，空对象也会占用首次采集机会。[事件 DTO](../dto/openai_response.go#L425)没有事件顶层 `usage`。参考项目[同时读取事件和响应中的用量](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/responses_to_chatcompletions.go#L415)。

**修复与验收**。分别跟踪结束原因是否已发送、是否已有可用的上游用量。允许后续帧补齐缺失信息，保留首份完整用量，避免重复累加。区分缺字段、空对象和明确报告的零值。优先使用响应内用量，必要时读取事件顶层。Messages 在取得用量或流真正结束后再发送最终用量和结束事件。上述四组内部结果都应为 105 / 40，输入 100、输出 5、缓存读取 4，客户端只结束一次。再测整个流都没有用量时仍能正常估算和结束。

### 30 缓存写入字段别名导致结算差异

**P1 · 关联第 12、26 项，限返回相应别名的兼容上游。** 使用第 12 项普通倍率，固定 `input_tokens=100`、`output_tokens=5`、`total_tokens=105` 和 `input_tokens_details.cached_tokens=4`。每次仅添加表中一个字段，值为 40。以下为第二组的完整用量对象。

```json
{
  "input_tokens": 100,
  "output_tokens": 5,
  "total_tokens": 105,
  "cache_creation_input_tokens": 40,
  "input_tokens_details": {"cached_tokens": 4}
}
```

先从原始 JSON 解析 Responses 响应，调用[非流式 Chat 转换](../service/openaicompat/responses_to_chat.go#L32)，再把转换结果交给 [`calculateTextQuotaSummary`](../service/text_quota.go#L367)。四组本地实测如下。

| `usage` 内的写入字段 | 识别的写入 tokens | 取整后额度 |
| --- | ---: | ---: |
| `input_tokens_details.cache_write_tokens` | 40 | 116 |
| `cache_creation_input_tokens` | 0 | 106 |
| `input_tokens_details.cache_creation_tokens` | 0 | 106 |
| `input_tokens_details.cached_creation_tokens` | 40 | 116 |

[Usage 和 InputTokenDetails](../dto/openai_response.go#L224)没有接收中间两种拼写，数据在解析时即已丢失。特别注意 `cache_creation_tokens` 与 `cached_creation_tokens` 相差一个 `d`。参考版本的[用量解析](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/types.go#L651)支持这些别名。[现有结算测试](../service/text_quota_test.go#L332)从 Go 结构体开始，无法发现 JSON 字段名不匹配。

**修复与验收**。在 Responses 用量解析时统一这些兼容字段，保留原生字段及项目现有的兼容拼写。明确多个字段并存时的优先级和显式零值语义，避免把同一笔写入累加两次。四组都从原始 JSON 开始断言写入 40、结算 116，再覆盖原生、Compact、流式和 Messages 回转。这里的 10 个额度单位是指定倍率的模拟差额，实际影响取决于渠道返回格式和配置。

### 31 失败终止帧可能被当作正常完成

**P1 · 关联第 20 项。** 将下列帧交给 Chat 流式回转处理器，再把事件名改成 `response.failed` 作为对照。

```text
data: {"type":"response.done","response":{"status":"failed","error":{"type":"server_error","message":"failed"}}}

data: [DONE]
```

- 使用 `response.done` 时，处理器返回空错误，生成 `finish_reason="stop"` 和 `[DONE]`，无输出也返回了 24 个预估输入 tokens。
- 使用 `response.failed` 时，同一 Chat 处理器返回 `failed` 错误。
- 原生 Responses 另测先发 `calling ping` 再发 `response.failed`。客户端可见失败事件，处理器却返回空错误和 26 个估算 tokens，[调用方](../relay/responses_handler.go#L157)会继续走正常用量处理。未执行实际扣款。

[Chat 终止分支](../relay/channel/openai/chat_via_responses.go#L444)按事件名进入完成逻辑，仅检查截断原因和工具状态。[错误分支](../relay/channel/openai/chat_via_responses.go#L509)没有覆盖终止别名中明确标记失败的响应。[原生路径](../relay/channel/openai/relay_responses.go#L94)转发事件后没有记录失败结果。

**修复与验收**。先检查明确的失败状态及错误对象，再决定是否生成成功结束帧。原生路径保留客户端已经收到的失败帧，内部记录失败，避免重复写错误或在已经输出后重试。分别测试无输出失败、部分输出后失败和上游提供真实用量的失败请求。失败状态、上游实报用量与是否结算应分别处理，不能由普通成功估算替代失败状态。

### 32 工具与文本交替输出时关闭未打开的内容块

**P1 · 关联第 19 项。** 对 `/v1/messages` 使用以下事件顺序，两个工具调用之间插入一段文字。

```text
data: {"type":"response.output_item.done","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ping","arguments":"{}"}}

data: {"type":"response.output_text.delta","delta":"calling ping"}

data: {"type":"response.output_item.done","item":{"type":"function_call","id":"fc_2","call_id":"call_2","name":"ping","arguments":"{}"}}

data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}}

data: [DONE]
```

实际 `content_block_start` 索引依次为 `0、1、3`，`content_block_stop` 索引为 `0、1、2、3`。客户端收到从未打开的索引 2 的关闭事件。最后的 `message_delta` 和 `message_stop` 已正常发出，仅检查消息收尾次数无法发现这个问题。

[Chat 工具索引](../relay/channel/openai/chat_via_responses.go#L241)在整个响应内递增。Claude 从文本切回工具时重设块起点，再把[全局工具索引加到新起点](../service/convert.go#L538)，导致第二个工具分配到 `2 + 1 = 3`。[关闭逻辑](../service/convert.go#L322)又把起点到最大索引之间的块全部关闭。

**修复与验收**。按实际打开的块维护工具调用与 Claude 索引的对应关系。对上例期望依次打开并关闭 0、1、2，且每个参数增量都属于已打开的工具块。再测连续并行工具、工具与推理摘要交替、同一调用的多段参数，检查每个索引严格遵循开始、增量、结束的顺序。

### 33 工具参数仅在完成事件提供时丢失

**P1 · 关联第 11、19 项。** 模拟兼容上游只在 `response.function_call_arguments.done` 提供完整参数，未发送参数增量，后续也未通过 `output_item.done` 重发参数。

```text
data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ping","arguments":""}}

data: {"type":"response.function_call_arguments.done","output_index":0,"item_id":"fc_1","arguments":"{\"city\":\"X\"}"}

data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}}

data: [DONE]
```

Chat 能收到工具名和调用 ID，拼接参数中没有 `city`。客户端无法取得完整的调用输入。[事件 DTO](../dto/openai_response.go#L425)没有接收事件顶层的 `arguments`，[完成事件分支](../relay/channel/openai/chat_via_responses.go#L442)也没有处理内容。参考项目的[参数补全逻辑](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/responses_to_chatcompletions.go#L380)会比较已发送的前缀。

**修复与验收**。按 `item_id` 或 `output_index` 定位同一个调用。若已发送参数是完成值的前缀，只补发未发送的部分。仅完成事件、部分增量后完成、全部增量后完成、随后又收到 `output_item.done` 四组均应只拼出一次 `{"city":"X"}`。两个并行调用应独立累积，前缀冲突时避免直接拼接两份 JSON。

### 34 路由预览改变真实请求头和条件判断

**P1 · 第 22 项修复引入的回归，影响其他 Chat 模型。** 不配置初始请求头覆盖。沿用第 22 项的 Sol 工具请求，保持 `reasoning_effort="none"`，使用以下有序操作。

```json
{
  "operations": [
    {
      "mode": "set",
      "path": "reasoning_effort",
      "value": "high",
      "conditions": [{"path": "header_override.x-stage", "mode": "full", "value": "ready"}]
    },
    {"mode": "set_header", "path": "X-Stage", "value": "ready"}
  ]
}
```

按顺序执行一次时，第一条操作读取不到 `X-Stage`，应保留 `none`，随后第二条操作才设置请求头。实际模拟上游在 `/v1/chat/completions` 收到了 `X-Stage: ready`、`reasoning_effort="high"` 和工具定义，路由也因此和最终档位不匹配。

另用 `gpt-4o` 将第一条操作换为条件相同的 `set_header X-Late=true`。上游同时收到 `X-Late: true` 和 `X-Stage: ready`，说明副作用不限于 GPT-6 模型。

**原因**。[预览](../relay/chat_completions_via_responses.go#L115)复制了请求 JSON，却把原始 `info` 传给 [`ApplyParamOverrideWithRelayInfo`](../relay/common/override.go#L178)。该函数会写回运行时请求头和审计记录。[正式覆盖](../relay/compatible_handler.go#L205)再次执行时从[已写回的请求头](../relay/common/override.go#L431)构造条件上下文。请求体本身没有连续修改两遍，但第二次计算已能看到第一次的副作用。

**修复与验收**。优先复用一次覆盖产生的请求体及上下文变更。保留预览时应隔离运行时请求头、审计记录等可变状态，只在选定最终路径后提交一次。两组分别断言 `none` 保留、`X-Late` 不存在，`X-Stage` 均正确设置。交换操作顺序后应能命中条件，Sol 工具请求应走 Responses。

### 35 路由预览与实际覆盖使用不同输入

**P1 · 关联第 21、22 项。** 以下三组均使用 `gpt-6-sol` 和 `ping` 工具，不依赖第 34 项的请求头副作用。普通 Chat 的无条件 `none → high` 已正确走一次 `/v1/responses`。

**场景 A，Messages 入口**。对以下请求配置 `{"reasoning_effort":"high"}`。

```json
{
  "model": "gpt-6-sol",
  "max_tokens": 200,
  "messages": [{"role": "user", "content": "hi"}],
  "thinking": {"type": "disabled"},
  "tools": [{"name": "ping", "input_schema": {"type": "object"}}]
}
```

[Messages 路由判断](../relay/claude_handler.go#L135)按原始 `thinking.disabled` 推导出 `none`。[覆盖后复检](../relay/claude_handler.go#L193)能校验档位，却没有重新选择路径。实测上游收到带 `high` 和工具的 Chat 请求。

**场景 B，条件依赖适配器转换后的字段**。在第 22 项的 Chat 请求中加入 `max_tokens: 200`，保留 `none`，配置以下覆盖。

```json
{
  "operations": [{
    "mode": "set",
    "path": "reasoning_effort",
    "value": "high",
    "conditions": [{"path": "max_completion_tokens", "mode": "full", "value": 200}]
  }]
}
```

[预览阶段](../relay/compatible_handler.go#L83)只有 `max_tokens`，条件不成立。[OpenAI 适配器](../relay/channel/openai/adaptor.go#L318)转换出 `max_completion_tokens` 后，正式覆盖命中，最终发往 Chat 的是 `max_completion_tokens=200`、`high` 和工具。此时应按[模型能力](../dto/gpt6.go#L141)选择 Responses。

**场景 C，反向覆盖后采样值消失**。同一 Chat 请求改为 `reasoning_effort="high"`、`temperature=0.6`，配置 `{"reasoning_effort":"none"}`。实际路由回到 Chat，档位为 `none`，温度已被[按原始档位执行的清理](../relay/channel/openai/adaptor.go#L344)删除。

**修复与验收**。让 Chat 和 Messages 走 OpenAI 兼容路径时共用一致的有效请求。明确条件匹配时可见的字段，先计算覆盖结果，再按最终模型和档位执行不可逆的字段清理。A、B 应只发一次 Responses 请求且保留工具，C 应保留 `temperature=0.6`，另测显式 0。保留原生 Claude、透传和高级自定义显式转换的边界。

### 36 模型覆盖后的后缀与类型校验不完整

**P1 · 关联第 03、18、22、27 项。** 通过模拟上游检查最终 JSON、`RelayInfo.UpstreamModelName` 和 `ReasoningEffort`。各组独立运行。

| 初始请求 | 参数覆盖 | 实测 |
| --- | --- | --- |
| Astra 原生 Responses，仅 `input="hi"` | `{"model":"gpt-6.3-astra-none"}` | 原样发出带 `-none` 的模型，档位日志为空 |
| Sol Chat，无工具、无显式档位 | 同上 | 同样发出带后缀的模型，上下文仍为 Sol |
| Astra 原生 Responses，无显式档位 | `{"model":123,"reasoning":{"effort":"none"}}` | 上游收到数字模型和非法档位，日志为 `none` |
| Sol Chat，带工具、档位 `high` | `{"model":"gpt-6.3-astra"}` | 路径和请求体已变为 Responses 和 Astra，`UpstreamModelName` 仍为 Sol |
| Astra Chat，档位 `high` | `{"reasoning_effort":123}` | 不带工具时本地 400，带工具走自动转换时本地 500，两者均未请求上游 |

**原因**。[路由阶段](../relay/compatible_handler.go#L90)只更新临时副本。原生 [Responses](../relay/chat_completions_via_responses.go#L167) 和 [Chat](../relay/chat_completions_via_responses.go#L248) 的最终检查忽略 `model` 类型解析错误，且没有重新拆分覆盖后引入的后缀。自动转 Responses 时，[重新解析 Chat DTO](../relay/chat_completions_via_responses.go#L367)失败走默认 500，与普通分支的类型错误处理不同。

**修复与验收**。对最终有效模型检查非空字符串、解析受支持的档位后缀，再按现有显式档位优先规则校验。未显式指定其他档位的 Astra `-none` 应本地拒绝，合法 `-max` 应拆分并记录。同步实际出站模型，保留原始模型用于权限和定价。覆盖配置类型错误应统一为明确的参数覆盖错误，建议对照当前直转分支返回 400 和 `SkipRetry`，上游调用为 0。

### 37 拒绝消息转换后变成空回复

**P1 · 既有 Chat 回转问题。** 对非流式转换器提供以下响应。流式对照使用事件 `{"type":"response.refusal.delta","delta":"refusal sample"}`，再发送带相同用量的 `response.completed`。

```json
{
  "model": "gpt-6.3-astra",
  "status": "completed",
  "output": [{
    "type": "message",
    "role": "assistant",
    "content": [{"type": "refusal", "refusal": "refusal sample"}]
  }],
  "usage": {"input_tokens": 100, "output_tokens": 5, "total_tokens": 105}
}
```

非流式客户端收到 `message.content=""`、`finish_reason="stop"`，缺少 `message.refusal`。流式返回也找不到原来的拒绝说明。两种路径均保留用量，客户端无法区分拒绝回答和空输出。

[输出内容 DTO](../dto/openai_response.go#L399)未接收 `refusal`，[非流式提取](../service/openaicompat/responses_to_chat.go#L109)只拼接文本，[流式分派](../relay/channel/openai/chat_via_responses.go#L308)没有处理拒绝增量。参考项目分别保留[消息的拒绝字段](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/responses_to_chatcompletions.go#L58)与[增量拒绝字段](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/responses_to_chatcompletions.go#L323)。

**修复与验收**。非流式保留 `message.refusal`，流式保留 `delta.refusal`。覆盖仅拒绝、多段拒绝、普通文本与拒绝并存，确保说明不丢失、不重复、结束原因和用量不被改写。

### 38 推理用量明细在转换时归零

**P2 · 关联第 20 项。** 在 `response.usage` 或非流式 `usage` 中包含以下输出明细。

```json
{
  "input_tokens": 100,
  "output_tokens": 5,
  "total_tokens": 105,
  "input_tokens_details": {"cached_tokens": 4, "cache_write_tokens": 40},
  "output_tokens_details": {"reasoning_tokens": 3}
}
```

Chat 流式和非流式均保留总量 105、输出 5、缓存写入 40，但 `completion_tokens_details.reasoning_tokens` 为 0。原生 Responses 处理器返回的内部用量中该值也为 0，原生 SSE 转发的原始字段仍在。这里确认的是明细丢失，未据此推断总额度错误。

[共享 Usage DTO](../dto/openai_response.go#L233)只有 Chat 的 `completion_tokens_details`，没有对应 Responses 的 `output_tokens_details`。[流式](../relay/channel/openai/chat_via_responses.go#L474)和[非流式](../service/openaicompat/responses_to_chat.go#L39)读取的是前者。参考项目会[解析两种字段](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/types.go#L659)并[映射输出明细](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/responses_to_chatcompletions.go#L485)。

**修复与验收**。从原始 JSON 建立测试，映射后推理明细为 3，输出仍为 5，总量仍为 105。推理 tokens 已包含在输出总量中，不应再加一次。补测仅有 Chat 兼容字段、两者并存和未提供明细。

**相关兼容差异**。额外发送独立的 `response.reasoning_text.delta` 测试标记，当前 Chat 流中未出现该标记。[当前分支被注释](../relay/channel/openai/chat_via_responses.go#L319)，[参考版本](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/responses_to_chatcompletions.go#L200)另有处理。推理明细计数与内容可见性应分开验证，修复计数无需改变现有内容转发策略。

### 39 Messages 输入用量与缓存分项重复

**P2 · 关联第 26 项，客户端统计口径与参考项目不同。** 使用第 38 项用量，让 Responses 分别经过非流式 Chat → Claude 和流式 `message_delta`。两者实际返回以下关键字段。

```json
{
  "input_tokens": 100,
  "cache_read_input_tokens": 4,
  "cache_creation_input_tokens": 40,
  "output_tokens": 5
}
```

写入量已正确恢复为 40，但按 Messages 客户端把三类输入相加时得到 `100 + 4 + 40 = 144`。上游报告的输入总数为 100。[参考项目](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/responses_to_anthropic.go#L109)把普通输入计算为 `max(100 − 4 − 40, 0) = 56`，分项合计为 100。

[当前转换函数](../service/convert.go#L283)把包含缓存的 `PromptTokens` 直接填入 `input_tokens`，又单列读取和写入。[新增测试](../service/convert_gpt6_test.go#L117)固定要求普通输入为 100。此差异发生在客户端用量展示，第 12 项原生字段的普通倍率结算仍为 116。

**修复与验收**。如果目标是对齐参考项目，只对输入总量已包含缓存的 OpenAI 用量做拆分，避免对本来就按 Claude 分项统计的来源再次扣减。流式和非流式应一致，覆盖无缓存、仅读取、仅写入、读写并存以及两类缓存计数重叠时普通输入不为负数。只转换客户端展示对象，保留内部结算用量。

### 第四轮建议修复顺序（修复前）

1. **先核对第 29–31 项的终止状态和实际用量**。从原始 JSON 或 SSE 开始，用同一个用例检查客户端返回、处理器返回的用量和结算输入。区分成功、截断与失败。
2. **优先消除第 34 项的预览副作用，再联测第 35、36 项**。以最终出站路径、请求头、请求体和实际调用次数为准。保留一个非 GPT-6 模型的对照用例。
3. **补足第 32、33、37 项的客户端回转**。逐个索引检查块的生命周期，拼接每个调用的参数，检查拒绝消息能到达客户端。
4. **核对第 38、39 项的字段语义**。将输出总量、推理明细和拆分后的输入用量分别断言。新增测试按仓库约定使用 `common.Unmarshal`，本次新增的[多轮测试](../service/convert_gpt6_test.go#L52)仍有一处直接调用 `json.Unmarshal`，可随测试调整一并统一。

## 第四轮修复记录

本轮以 `4df370af` 为基线。第 29–39 项的复现输入已转为仓库中的回归用例。第 09、10 项沿用原决定，请求体透传、原始模型的权限校验和手动定价规则保持不变。

### 终止事件、用量和结算

- **29**　[Responses 用量解析](../dto/responses_usage.go)区分字段缺失、空对象和明确的零值。先读 `response.usage`，缺项再读事件顶层 `usage`。输入输出齐全后保留首份计数，后续终止帧不累加。[Chat 回转](../relay/channel/openai/chat_via_responses.go)单独记录首个结束原因，等流结束再发最终用量与结束事件。实测空对象后补齐、分帧补齐、仅顶层用量均得到输入 100、输出 5、缓存读取 4、写入 40。上游明确报告输入输出为 0 时保留 0，只有文本且全程缺少计数时仍可估算。
- **30**　原生、Compact、Chat 和 Messages 共用用量转换。`input_tokens_details.cache_write_tokens` 与 `cached_creation_tokens` 沿用取非负较大值的规则，两者都缺失才回退至嵌套 `cache_creation_tokens`，最后读取顶层 `cache_creation_input_tokens` 等兼容字段。原生明确写入 0 时，备用字段的 40 不会覆盖它。[普通倍率结算测试](../service/text_quota_test.go)从原始 JSON 开始，四种拼写各自得到 116，显式零写入的对照组得到 106。
- **31**　[原生流式处理器](../relay/channel/openai/relay_responses.go)和 Chat 回转统一检查事件类型、失败状态和错误对象。已经发出内容时只发一次错误，原生路径保留上游失败帧，[控制器](../controller/relay.go)跳过追加错误。失败不生成成功结束帧，不重试，也不按成功请求补估用量。处理器保留失败帧实报的用量，调用方沿用原有错误处理和退款流程，本轮未新增失败扣费规则。
- **38**　优先读取 `output_tokens_details`，兼容 `completion_tokens_details`。推理明细 3 已包含在输出 5 里，总量保持 105。原始推理内容的转发策略保持不变。
- **39**　[Messages 转换](../service/convert.go)只在展示时拆分包含缓存的 OpenAI 输入。普通输入为 `max(100 − 4 − 40, 0) = 56`，内部结算使用的输入仍为 100。已按 Anthropic 语义拆分的用量保留原值，重叠计数不会使普通输入为负。

### 工具调用和拒绝消息

- **32**　按每组实际打开的工具块维护索引。工具、文本、工具依次打开和关闭 0、1、2，平行调用各自接收参数并关闭一次。流式 Messages 只产生一次 `message_delta` 和一次 `message_stop`。
- **33**　按 `item_id` 或 `output_index` 找到调用，比较已发参数和完成值。只发送匹配前缀之后的剩余内容。仅完成事件、部分增量、完整增量、重复完成、并行调用均可正确拼接。完成值与已发前缀冲突时保留已发送部分，避免拼出两份 JSON。复审还补测了重复的 `output_item.done` 缺少 `call_id` 的情况。
- **37**　[非流式转换](../service/openaicompat/responses_to_chat.go)将多段拒绝说明合并至 `message.refusal`，流式 Chat 输出 `delta.refusal`，Messages 展示对应文本。仅拒绝和普通文本与拒绝并存两种输入都保留原结束原因和用量。

### 参数覆盖和路由

- **34**　[Chat 和 Messages 的公共覆盖处理](../relay/chat_completions_via_responses.go)在 OpenAI、Azure 路径只执行一次操作。仍需提前选路的渠道用独立条件上下文预览，预览不会写回请求头和审计记录。先判断再设置 `X-Stage` 时保留 `none`，反向顺序得到 `high`。`gpt-4o` 对照请求未多出 `X-Late`。
- **35**　条件可以读取适配器生成的 `max_completion_tokens=200`。按覆盖后的实际模型、工具和档位选择路径，再按有效档位保留或清理采样值。Messages 中的 `thinking.disabled` 被覆盖为 `high` 时，OpenAI、Azure 和 Codex 的模拟上游都只收到一次 Responses 请求。反向覆盖为 `none` 时，Chat 和原生 Responses 均保留 `temperature=0` 和 `top_p=0.6`。高级自定义显式转换仍按目标协议复检。
- **36**　校验最终模型为非空字符串，拆分受支持的推理后缀，并保留显式档位和持久推理配置的优先级。同步 `UpstreamModelName` 和日志档位。Astra 的 `-max` 会拆为基础模型与 `max`，未被显式档位覆盖的 `-none`、数字模型、空模型及数字档位都返回 400 和 `SkipRetry`，模拟上游调用次数为 0。

### 复审补充与验证

复审沿调用链检查到控制器优先重试带 `channel:` 前缀的错误，可能绕过参数覆盖错误的 `SkipRetry`。已在渠道重试判断前拦截本地标记不可重试的参数覆盖 400 和已转发的流式错误。[控制器测试](../controller/relay_retry_test.go)同时确认其他可重试的渠道错误仍能切换渠道。

竞态检测复现了两处并发问题。[流式扫描器](../relay/helper/stream_scanner.go)原先可能在工作协程发送停止信号时关闭通道。现改用共享取消信号，退出时关闭上游响应体以解除阻塞，等工作协程退出后再读状态。并行扫描测试还发现[日志轮转计数](../logger/logger.go)存在并发读写，现使用原子计数，文件替换仍由原有互斥锁保护。

回归入口为[出站请求测试](../relay/gpt6_override_test.go)、[流式及非流式回转测试](../relay/channel/openai/responses_compat_test.go)、[用量字段测试](../dto/openai_response_cache_test.go)、[Messages 用量测试](../service/convert_gpt6_test.go)和[结算测试](../service/text_quota_test.go)。使用本地 HTTP 模拟上游和内存中的 JSON、SSE，未请求真实供应商，也未执行生产扣款。

| 检查 | 本次结果 |
| --- | --- |
| `go test -count=1 ./...` | 通过，28 个有测试的包 |
| `go build ./...` | 通过 |
| `go vet` 检查所有修改涉及的包，以及 Codex、高级自定义渠道 | 通过 |
| `go test -race` 定向检查 `relay/channel/openai`、`relay`、`relay/helper`、`service`、`dto` | 通过，覆盖流式扫描、参数覆盖、用量、工具和拒绝消息。环境缺少 GCC，使用临时 Zig C 编译器及外部链接，未改变项目依赖 |
| `go vet ./...` | 未通过。未改动的 `common/custom-event.go` 有锁值复制告警，`common/email_test.go` 有 IPv6 地址格式告警，部分其他渠道适配器存在不可达代码 |
| `git diff --check` | 通过 |

### 第四轮复审后边界补强（16f63c245 之后）

在 `16f63c245` 复审时补充修复了两处低概率边界一致性问题：

- **用量明细补全边界**（[dto/responses_usage.go](../dto/responses_usage.go)）：此前 `ResponsesUsage.merge` 在 `input_tokens` 与 `output_tokens` 均非空时直接返回，若同帧顶层 `event.usage` 或后续终止帧仅补充缺失的 `input_tokens_details` / `output_tokens_details` / 缓存写入别名，会被提前跳过。现改为在输入、输出与总量不冲突时允许补全缺失明细，仍拒绝计数冲突的重复终止帧，防止不同快照串数或破坏显式零值语义。
- **非流式 HTTP 200 失败体检测统一**（[relay/channel/openai/relay_responses.go](../relay/channel/openai/relay_responses.go)、[relay/channel/openai/chat_via_responses.go](../relay/channel/openai/chat_via_responses.go)、[relay/channel/openai/relay_responses_compact.go](../relay/channel/openai/relay_responses_compact.go)）：与流式 `responsesStreamError` 对齐，非流式原生 Responses 和 Chat/Messages 回转检查 `status="failed"` 及 `error.type` / `error.message` / `error.code`。第四轮的 Compact 仅检查错误对象，只有失败状态的分支在[第五轮补齐](#失败空流与-compact-换价)。

新增回归用例位于 [dto/openai_response_cache_test.go](../dto/openai_response_cache_test.go)（`TestResponsesUsageMergeDetailsAfterCounts`）与 [relay/channel/openai/responses_compat_test.go](../relay/channel/openai/responses_compat_test.go)（`TestResponsesTerminalUsage` 新增 `counts then details`、新增 `TestResponsesNonStreamFailure`），已通过 `go vet ./dto ./relay/channel/openai`、`go test -count=1 ./dto ./relay/channel/openai ./relay ./service ./controller`、`go build ./...` 与 `git diff --check`。

## 第五轮线路计费修复记录

本轮从 `31e941c6` 开始，沿[线路价格选择](../relay/helper/price.go)、[上游用量解析](../dto/responses_usage.go)、[文本结算](../service/text_quota.go)、[音频结算](../service/quota.go)检查到 [SettleBilling](../service/billing.go)。对照的是交给计费会话的最终额度。预扣与最终额度之差仍由原计费会话处理。没有调整后台价格、用户权限或线路选择规则。

### 测试价格与对账方法

使用模型 `gpt-6.3-astra`，分组倍率为 1，每计价单位折算 500000 额度。除折扣用例外，用户线路系数为 1。以下数字用于复算本轮示例，实际价格取决于后台配置。

| 计费方式 | 测试配置 | 输入 100、输出 5，均为文本 |
| --- | --- | --- |
| 倍率 | 模型倍率 1，线路倍率 2，补全倍率 2，缓存读取 0.1、写入 1.25，音频倍率 3、音频补全倍率 1 | `(100 + 5 × 2) × 2 = 220` |
| 表达式 | `tier("base",p*2+c*4+cr*0.2+cc*2.5+ao*6)` | `(100 × 2 + 5 × 4) × 500000 / 1000000 = 110` |
| 按次 | 单价 0.065 | `0.065 × 500000 = 32500` |

表达式中 `p`、`c` 分别表示扣除独立计价分项后的输入和输出，`cr`、`cc`、`ao` 分别表示缓存读取、缓存写入和音频输出。只有表达式引用相应变量时才从总量中剔除该分项，详见[计费表达式说明](../pkg/billingexpr/expr.md)。为用户单独设置 0.5 的线路系数后，表中普通文本的三种结果依次为 110、55、16250。

### 40 总量与单侧用量缺失

**复现与影响。** 上游只返回 `{"total_tokens":105}` 时，旧逻辑会把用量视为齐全。结算读取的输入、输出却都为 0，可能触发零用量处理。另一个实测例子是只返回 `{"output_tokens":5}`，请求已有 24 个预估输入 token。旧倍率结算仅收 20，补齐输入后为 `(24 + 5 × 2) × 2 = 68`。

[统一转换](../dto/responses_usage.go#L258)先判定哪些计数可以直接确定。原生 Responses、Chat/Messages 自动转换的流式和非流式响应，以及 Compact 成功响应均采用以下规则。

| 上游用量 | 本地已知条件 | 最终输入 / 输出 | 依据 |
| --- | --- | --- | --- |
| `input_tokens=100, output_tokens=5` | 任意估算 | 100 / 5 | 双侧实报优先 |
| `total_tokens=105, output_tokens=5` | 无 | 100 / 5 | 由一致的总量减去已报侧 |
| `total_tokens=105` | 预估输入 100、输出 5 | 100 / 5 | 按估算比例拆分，取整后另一侧取余 |
| `total_tokens=105` | 两侧预估均为 20，缓存读取 90，推理 10 | 90 / 15 | 总量允许时，输入和输出不能低于已报明细所需的数量 |
| `total_tokens=105` | 仅预估输入 80 | 80 / 25 | 优先满足可估的一侧 |
| `total_tokens=105` | 无预估、无明细 | 105 / 0 | 全部归入输入，避免凭空放大输出费用 |
| `input_tokens=100` | 有输出文本 | 100 / 估算输出 | 只补缺失侧，并保留上游明细 |
| `input_tokens=0, output_tokens=5` | 预估输入 24 | 0 / 5 | 明确的零值不补估 |
| `total_tokens=0` 或双侧明确为 0 | 有预估 | 0 / 0 | 保留零用量处理 |

[原生处理器](../relay/channel/openai/relay_responses.go)和[回转处理器](../relay/channel/openai/chat_via_responses.go)优先使用已收集的输出增量，缺少增量时可从终止响应中提取文本、拒绝说明和函数调用内容。[Compact](../relay/channel/openai/relay_responses_compact.go)使用请求预估和可用的输出内容。采用估算时标记 `ContextKeyLocalCountTokens`。**只有总量时无法还原供应商真实的输入输出比例**，即使总量完全一致，输入、输出价格不同也会造成金额差异。

### 41 混合音频与按次价格

以下为触发漏计的最小用量示例。上游只提供音频明细，未提供 `text_tokens`。

```json
{
  "input_tokens": 100,
  "output_tokens": 5,
  "output_tokens_details": {"audio_tokens": 2}
}
```

旧 Chat 音频分支只读文本明细，实际仅计算 `2 × 3 × 2 = 12`。原生 Responses 和 Messages 在相同条件下可能按纯文本结算 220。另一个问题是按次价格已在预扣阶段确定，但音频结算没有把 `ModelPrice` 传给计算函数，导致实收为 0。

- [结算分流](../relay/chat_completions_via_responses.go#L191)让原生 Responses、Chat 和经 Responses 回转的 Messages 在有音频 token 且模型配置了音频倍率时使用相同的音频结算逻辑。原生 `gpt-4o-audio` 的专用入口保留。
- [音频用量计算](../service/quota.go#L150)在文本明细为 0 且总量大于音频量时，以该侧总量减音频量补足文本。非零文本明细直接使用，纯音频不再补文本。缓存读写和图片按各自倍率计价，普通文本余量最低为 0。
- 本例的倍率结果为 `(100 + 3 × 2 + 2 × 3 × 1) × 2 = 224`。表达式单列 `ao`，故 `c = 5 − 2 = 3`，结果为 `(100 × 2 + 3 × 4 + 2 × 6) / 2 = 112`。若再报告缓存读取 80，倍率和表达式结果分别为 80、40。
- 音频和实时语音结算均传递有效按次价格。0.065 的按次线路收取 32500，混合音频使用 0.5 用户系数时收取 16250。表达式结算成功时只采用表达式计算的基础费用，避免再叠加倍率费用。

### 42 终止帧明细合并与冲突处理

**复现与影响。** 第一帧已有输入 100、输出 5，第二帧只报总量 999 和缓存读取 80。旧逻辑只核对同名字段，允许第二帧的缓存数据进入结算，倍率额度从 220 降到 76。

```text
data: {"type":"response.done","response":{"usage":{"input_tokens":100,"output_tokens":5}}}

data: {"type":"response.completed","usage":{"total_tokens":999,"input_tokens_details":{"cached_tokens":80}}}
```

[用量合并](../dto/responses_usage.go)用指针区分未提供和明确的 0。同帧先读 `response.usage`，再由事件顶层 `usage` 补缺。后续终止帧逐字段补齐，并校验已有计数、输入输出之和与总量是否一致。若新增计数与之前的计数冲突，整份新增用量都跳过，避免只取其中的优惠明细。

| 首份用量 | 后续终止帧 | 结算结果 |
| --- | --- | --- |
| 输入 100、输出 5，未报缓存读取 | 仅补缓存读取 80 | 接受明细，倍率 76、表达式 38 |
| 同上，明确缓存读取 0 | 缓存读取 80 | 保留 0，倍率 220、表达式 110 |
| 同上，未报总量 | 总量 999，缓存读取 80 | 拒绝冲突用量，倍率 220、表达式 110 |
| 明确 `cache_write_tokens=0` | 顶层 `cache_creation_input_tokens=40` | 保留首个明确的 0 |
| 输出 5，推理明细 3 | 补音频输出 2 | 保留两项明细，输出仍为 5，推理不重复计费 |

单个对象内仍沿用第 30 项缓存写入别名优先级。跨帧的第一个明确值优先，重复终止事件不会累加 token。

### 43 内置工具按实际调用计费

旧非流式路径可能把 `tools` 中声明的搜索能力当成已执行调用。声明联网搜索和文件搜索但未使用时，原生请求实收 6470，正确结果为 220。相反，Chat 回转实际执行一次联网搜索时可能只收文本费用 220。

[工具调用统计](../relay/channel/openai/relay_responses.go)同时检查非流式 `output`、流式 `response.output_item.done` 和终止帧的 `response.output`。`web_search_call` 计入 `web_search_preview`，`file_search_call` 计入 `file_search`。仅声明工具、`output_item.added` 和同名普通 `function_call` 均不产生搜索费用。

- 通过 `call_id`、`id`、`item_id` 识别重复调用。缺少 ID 时结合 `output_index` 和单份输出中的调用数，取已识别调用数、完成事件计数和各终止快照计数的最大值。完成事件与最终结果只有一边携带 ID 时，同一调用计一次。两个不同 ID 的调用计两次。
- 第一份终止输出只有文本，后续终止帧才出现搜索时，仍补记搜索。失败响应不写入成功调用统计。图片生成调用同时保留质量和尺寸，沿用现有定价。
- [文本和音频共用的附加费计算](../service/text_quota.go#L279)沿用现有工具价格及分组倍率。表达式结算优先使用分组前的实际额度合并工具费，再统一取整。按次线路免工具附加费。音频消费日志同步记录搜索次数和单价。

下表使用一次联网搜索 5000、一次文件搜索 1250 的测试额度。每行输入 100、输出 5，音频行包含 2 个音频输出 token。

| 实际调用 | 倍率 | 表达式 | 按次 |
| --- | ---: | ---: | ---: |
| 只声明工具，未调用 | 220 | 110 | 32500 |
| 联网搜索一次，完成事件和终止帧重复上报 | 5220 | 5110 | 32500 |
| 联网搜索两次，调用 ID 不同 | 10220 | 10110 | 32500 |
| 联网搜索与文件搜索各一次 | 6470 | 6360 | 32500 |
| 混合音频与一次联网搜索 | 5224 | 5112 | 32500 |
| 混合音频与一次文件搜索 | 1474 | 1362 | 32500 |

### 失败、空流与 Compact 换价

1. **失败体只含状态。** 第四轮记录高估了 Compact 的覆盖范围。HTTP 200 返回 `{"status":"failed","usage":{}}` 且没有 `error` 对象时，旧实现可能按成功响应估算。[Compact 响应结构](../dto/openai_compaction.go)现保留状态，并在写回客户端和估算前复用统一失败检查。该例返回 502，模拟计费会话没有收到成功结算。
2. **空流。** 只有 `data: [DONE]`，无 Responses 终止事件、无文本和计数时，Chat、Messages 过去会把预估输入 24 当作实际用量，倍率、表达式和按次分别收取 48、24、32500。现在与原生入口一致，三种模式均按 0 结算。正常完成但缺少用量的响应仍按第 40 项处理。
3. **映射后变更计费模式。** 将 `gpt-6.3-astra` 映射到 `mapped`，目标 `mapped-openai-compact` 配置按次 0.037。旧表达式快照可能让结算继续采用原价 110。[Compact 结算](../relay/responses_handler.go#L165)在重算目标价格前暂存原价格、表达式快照和请求输入，清除旧表达式状态，按映射目标结算 18500，随后恢复原定价字段。三种原始计费模式都验证了这一切换。
4. **并发与订阅状态。** 竞态检测发现，Compact 结算后写回模型名与异步性能统计读取模型名并发发生。现只恢复定价相关字段，不再重复写模型名。结算沿用原请求对象，便于计费会话更新订阅差额并供消费日志和余额提醒读取。

### 第五轮验证范围与复跑方法

独立验收使用内存 SQLite、模拟 HTTP 上游和记录最终额度的计费会话。成功请求核对结算次数及额度，失败请求核对没有成功结算。实时语音用例直接调用结算函数。下表为临时 Go overlay 在基线和修复版本上的同组对照结果，按次组多一个实时语音用例。

| 计费模式 | 场景数 | 基线通过 | 基线失败 | 修复后通过 |
| --- | ---: | ---: | ---: | ---: |
| 倍率 | 57 | 22 | 35 | 57 |
| 表达式 | 57 | 25 | 32 | 57 |
| 按次 | 58 | 45 | 13 | 58 |
| 合计 | 172 | 92 | 80 | 172 |

172 是本次独立验收的场景数，临时 overlay 未纳入仓库。仓库保留了[用量与冲突用例](../dto/openai_response_cache_test.go#L110)、[跨协议响应与工具统计用例](../relay/channel/openai/responses_compat_test.go#L318)、[Chat 自动转换用例](../relay/responses_handler_test.go#L68)和[三种模式的结算用例](../service/text_quota_test.go#L557)。可在仓库根目录复跑本轮核心回归。

```bash
go test -count=1 -run 'TestResponsesUsage(MergeExplicitZeroAndConflicts|HasCountsAndFallback)$' ./dto
go test -count=1 -run 'TestResponses(PartialAndTotalOnlyUsageAcrossPaths|BuiltInToolCountingAndImageGeneration)$' ./relay/channel/openai
go test -count=1 -run '^TestChatViaResponsesInitializesAndTracksBuiltInSearchCalls$' ./relay
go test -count=1 -run 'Test(CalculateAudioConsumeQuotaFixedPriceAndMixedUsage|ResponsesTotalOnlyAndBuiltInToolBillingParity)$' ./service
```

全量 `go test -count=1 ./...` 通过，覆盖 28 个有测试的包。`go build ./...`、相关包的 `go vet` 和 `git diff --check` 通过。定向 `go test -race` 覆盖 `dto`、`relay`、`relay/helper`、`relay/channel/openai`、`service`、`controller` 以及独立验收场景，修复 Compact 并发读写后通过。未请求真实供应商，未对生产钱包或订阅执行扣款，也未核验供应商账单。

## 第六轮 Codex 工具调用完整性修复记录

### 范围与线上反馈

本轮在 `b690f275` 上使用本地 HTTP 模拟上游，经过参数校验、渠道适配、请求发送、流式解析和模拟计费会话。用例中出现的模型名仅用于选择代码路径。测试没有调用真实模型、执行模型脚本、操作生产余额或修改 `code_mode_host`。

- **原生路径。** Codex 的 `/v1/responses` 由 [Codex 适配器](../relay/channel/codex/adaptor.go)转入 [Responses 处理器](../relay/channel/openai/relay_responses.go)。正常事件继续转发原始 JSON，工具状态用于检查一致性及回退估算。非流式响应保留原始响应体。
- **转换路径。** Chat Completions 或 Messages 自动转到 Responses 时，由[转换处理器](../relay/channel/openai/chat_via_responses.go)重新构造目标格式。第 49–51 项是这条路径的兼容问题，不能直接用来解释原生 Codex 的故障。
- **线上证据。** 有用户反馈 `gpt-6.2-sol` 的 `exec` 脚本末尾出现异常字符并报 `SyntaxError`。本地项目日志只到 2026-11-08，未找到对应失败请求。测试没有复现网关给正常脚本追加字符的行为。关闭客户端工具宿主后 MCP 调用减少，也不能据此判断异常字符由模型、上游代理、本站还是客户端产生。

正常对照使用含中文、换行、引号及 emoji 的长脚本，和普通函数调用交错返回。将响应按 8,071 字节分批写入，单个事件超过 64 KiB。模拟 Codex 渠道的 `gpt-6.3-astra`、`gpt-6.2-sol` 以及 OpenAI 渠道的 `gpt-6.3-astra` 三组都逐一比对了 8 个事件的 JSON 内容，修复前后均一致。还核对了历史调用及结果、MCP 定义、`parallel_tool_calls=false`、`tool_choice`、`prompt_cache_key` 与非流式响应体。

### 44 断流与成功结算混淆

**复现。** 先返回 `response.output_item.added`，再返回参数前缀 `{"x":`。分别让上游直接关闭连接、声明比实发内容长 99 字节的 `Content-Length`、截断下一帧 JSON，或提前发送 `[DONE]`。原生处理器此前只检查上游显式错误，读取错误可能只进日志。转换路径还会自行生成 `tool_calls` 或 `tool_use` 结束标志。

**修复。** [流结束判断](../relay/channel/openai/responses_tools.go)同时检查扫描结果和终止事件。已收到事件的请求须有 `response.completed`、`response.done` 或 `response.incomplete`。后者仍保留输出长度或内容过滤等原因。超时、客户端断开、读取异常及无法解析的事件走错误分支。保留第五轮只有 `[DONE]` 且没有数据的空流零用量行为。完全没有数据也没有结束标记的 EOF 按中断处理。

**结算边界。** 错误返回保留已读到的上游计数，不用半截输出补估，不应用成功请求的工具附加费。处理器向上返回错误，沿用控制器的失败退款流程。已经发送内容时禁止自动重试，避免同一个工具执行两遍。可写的流发送协议对应的错误事件，已收到上游失败事件时不重复发送。实际扣费和退款仍取决于生产计费会话，本次只核对模拟会话是否进入成功结算。

| 测试输入 | 基线模拟结算 | 修复后 |
| --- | ---: | --- |
| 完整终止帧，输入 100、输出 5 | 110 | 110 |
| 函数参数只有前缀，普通 EOF | 32 | 返回错误，无成功结算 |
| HTTP 读取出现 `unexpected EOF` | 32 | 返回错误，无成功结算 |
| 下一条数据的 JSON 被截断 | 32 | 返回错误，无成功结算 |
| 自定义脚本传输中出现 `unexpected EOF` | 0 | 返回错误，无成功结算 |
| 上游显式 `response.failed` | 无成功结算 | 保留失败语义 |

本轮模拟输入预估为 24，模型和分组倍率均为 1，输出倍率为 2。表中的 0 代表调用过结算且额度是零，与没有调用成功结算不同。

### 45 SSE 多行工具事件丢失

一次 HTTP 写入分片可以跨越 JSON 内部任意字节。同一 SSE 事件包含多行 `data:` 则是另一种情况，需按[事件流解析规则](https://html.spec.whatwg.org/multipage/server-sent-events.html#event-stream-interpretation)用换行拼接。例如下列两行共同描述一次完成事件。

```text
event: response.output_item.done
data: {"type":"response.output_item.done",
data: "item":{"type":"custom_tool_call","id":"ct","call_id":"a","name":"exec","input":"text(1)"}}

```

原实现逐行解析，产生两次错误并丢掉整个工具事件，后面的 `response.completed` 仍能通过。[Responses 扫描器](../relay/helper/stream_scanner.go)现按空行分隔事件，支持 CRLF、注释行和省略空行的相邻单行 JSON。多行数据受单事件大小上限约束。回写时为每行保留 `data:` 前缀，客户端按 SSE 规则拼接后能拿到相同 JSON。其他渠道仍沿用逐行处理。无法恢复的损坏事件按第 44 项失败。

### 46 写入或刷新失败仍继续转发

原实现忽略部分 `Write` 和 `Flush` 返回值。测试让脚本增量写入返回 `io.ErrClosedPipe`，基线未交付脚本仍继续发送完成帧。[事件写入](../relay/helper/common.go)现检查写入错误和短写，[刷新处理](../service/http.go)在底层支持 `FlushError` 时获取刷新错误，普通和 Compact 非流式 Responses 也检查响应复制错误。失败时停止后续发送，禁止重放请求或再追加 HTTP JSON 错误体。

回归覆盖写入失败、短写、刷新失败和上游读取失败。三种下游写入异常都不再发送后续完成帧。底层返回成功只能说明本地写入调用成功，无法证明客户端实际收齐或执行了脚本。

### 47 自定义工具脚本未计入输出估算

以前只累计普通函数参数等增量，忽略 `response.custom_tool_call_input.delta` 和 `custom_tool_call.input`。当上游不返回 `usage` 时，约 120 KiB 的脚本在测试配置中只结算了 24 个输入额度。

[工具调用状态](../relay/channel/openai/responses_tools.go)现按调用关联自定义脚本和函数参数，合并增量、参数完成事件、`output_item.done` 及终止帧快照。只拼接缺少的后缀，重复快照不会重复计量。非流式回退也读取工具名和脚本。完整实报计数和明确零值继续优先，缺失分项沿用第 40 项的回退规则。

相同脚本修复后估算输出 43,060 个 token，模拟结算为 `24 + 43060 × 2 = 86144`。这是该样例在项目估算器下的结果，不能当作供应商账单。短脚本回归同时校验增量与多个完整快照合计只计一次。

### 48 多轮工具输入和执行结果漏估

[请求用量提取](../dto/openai_request.go)以前只读取消息的 `content`。现在额外提取 `function_call.arguments`、`custom_tool_call.input`、工具名，以及两类 `*_call_output.output`。结果为内容数组时复用文本、图片和文件的解析规则。Chat 请求在自动转换前也会把历史调用和自定义定义纳入估算。

开启本地 Token 统计，在同一条 `hello` 消息后放入两个工具调用，分别将两段结果从空串增加到各 120,000 个 ASCII 字节。基线两次均估算 1 个 token。修复后空结果为 11，合计 240,000 字节时为 45,012。此变化会影响基于本地估算的预扣与缺失用量回退，完整实报仍按原线路价格结算。启用提示词检查时也会检查新增的文本。

### 49 最终帧补全、迟到的调用标识与冲突

原转换器只根据增量和部分完成事件发出调用。上游只在 `response.completed.response.output` 给完整函数时，客户端收到普通结束标志。若先给 `{"x":` 再在最终帧给 `{"x":42}`，原实现仅交付前缀。缺少 added 事件时还可能先用 `item_id` 发送一次，再用 `call_id` 发送一次。

现按 `call_id`、`item_id` 和 `output_index` 关联同一调用。已有标识优先于终止快照中可能压缩过的数组位置。尚未获得调用身份时暂存参数，最终帧可补出整个调用或缺失后缀。已确认内容不被重复完成帧覆盖。参数前缀冲突、调用身份矛盾或正常完成时函数参数仍为残缺 JSON，会阻止转换器发送成功结束标志。自定义脚本按原始字符串处理，不对 JavaScript 做 JSON 语法判定。

复测仅最终帧、缺尾、缺 added、重复完成帧和交错文本。Chat 与 Messages 均能还原单次 `run({"x":42})`。当已发送内容和最终快照矛盾时，网关无法撤回先前写出的字节，会结束该流并报错。

### 50 Chat 自定义工具双向转换

[Chat 转 Responses](../service/openaicompat/chat_to_responses.go)将 `tools[].custom` 中的名称、描述及格式展开，转换具名工具选择。历史自定义调用保留 `input`，其结果通过相同的 `call_id` 写为 `custom_tool_call_output`。普通函数继续用 `function_call_output`。

[非流式反向转换](../service/openaicompat/responses_to_chat.go)及流式转换返回 `type=custom` 与 `custom.name/input`，不会额外附带空的 `function`。测试用含中文的脚本进行双向转换，核对工具定义、选择、调用 ID、原始脚本及结果类型。当前 Messages 和 Gemini 转换器没有等价的自由文本工具表示，遇到该类型会明确报错，避免悄悄丢掉调用并显示正常结束。原生 Responses 不受此限制。

### 51 Messages 中工具与文本交错

在函数参数 `{"x":` 和 `42}` 之间插入文本 `wait`，原 Messages 转换会提前关闭工具块，再忽略没有重复携带工具名的参数。现在由 [Responses 转换器](../relay/channel/openai/chat_via_responses.go)按发现顺序暂存并行调用，参数完整后再交给 Messages 生成工具块。工具未完成时插入的普通文本可能先于工具块到达。Chat 仍可按增量发送参数。

复测保留文本 `wait` 和完整参数 `{"x":42}`，只出现一次工具名称，结束标志为 `tool_use`。已有并行调用、工具与文本交替、块开始和结束索引配对的测试继续通过。

### 52 过滤无关字段时大整数被改写

请求带有默认移除的 `service_tier` 时，原过滤器将整个请求解码到动态对象，工具 schema 中的 `9007199254740993` 被舍入为 `9007199254740992`。[请求字段过滤器](../relay/common/relay_info.go)现在保留未改动字段的 JSON 原始值，仅对需要处理的 `stream_options` 拆开一层。回归直接比对工具枚举和嵌套选项里的数字原文，避免用浮点比较掩盖精度差异。此保证针对该过滤步骤，不涵盖管理员自行编写的参数覆盖规则。

### 53 图片工具过滤后选择失效

继续保留原有过滤 `image_generation` 的策略。此前工具定义已删除，出站 `tool_choice` 还能指向被删除的图片工具。[请求校验](../relay/helper/valid_request.go)现在对强制选择该工具、允许列表引用该工具，或过滤后无工具可选却仍指定 `required` 的请求返回 HTTP 400，跳过重试和上游调用。透传 JSON 的过滤函数也执行同样校验。若仍有其他工具，普通 `required` 选择保留。

### 第六轮提交前复核

复核时又用以下四类输入检查工具完整性。新增用例先在待提交版本上复现异常，修复后再次运行。对应的[流式与跨协议回归](../relay/channel/openai/responses_integrity_test.go)和[非流式错误回归](../relay/channel/openai/responses_compat_test.go)均已保留。

| 关联项 | 复现条件 | 修复和验证结果 |
| --- | --- | --- |
| 45、46 | 在脚本增量的 JSON 字符串中放入非法字节 `0xff`。原生路径会继续转发坏字节，转换路径解码时可能出现 `�` | [Responses 解码](../relay/channel/openai/relay_responses.go)在完整事件组装后、JSON 解码前校验 UTF-8。丢弃损坏事件并返回错误，不发送成功结束标记。非流式 Responses 与 Compact 收到无效字节时在写回前返回 502 |
| 49、50 | 已收到非空脚本，随后自定义工具完成帧或最终快照明确给出 `input=""` | [工具状态](../relay/channel/openai/responses_tools.go)区分字段缺失与显式空串。空串与非空增量冲突时返回错误。正常 added 帧中的空占位不受影响 |
| 49、51 | 上游只生成 `{"x":`，并以 `max_output_tokens` 结束。旧转换逻辑可能把这段残缺 JSON 封装成可调用的工具 | Messages 流式和非流式都保留 `max_tokens` 与上游用量 100 输入、5 输出，不生成残缺的 `tool_use`。若上游声明正常完成却给出残缺 JSON，转换器返回错误。Chat 已经发送的增量无法撤回 |
| 52 | 函数实际返回参数 `{"nested":[9007199254740993]}`。先前只验证了请求过滤，非流式 Messages 及流式和非流式 Gemini 仍可能在转换时舍入为 `9007199254740992` | [输出转换](../service/convert.go)保留嵌套参数的 JSON 数字原文。逐一检查两种目标协议的流式、非流式响应，四种组合均保持原值 |

**故障归因边界。** 注入非法字节可以复现解码替换字符。上游若已经发来合法 UTF-8 编码的异常文本或存在语法错误的 JavaScript，编码检查无法判断脚本是否正确。本地构造的坏字节样例无法证明线上 `gpt-6.2-sol` 报错经过了相同路径。

### 第六轮验证与后续定位

仓库中保留了[流式完整性与异常写入测试](../relay/channel/openai/responses_integrity_test.go)、[多行扫描器测试](../relay/helper/stream_scanner_test.go)、[入口错误码测试](../relay/helper/responses_tools_test.go)、[历史与过滤测试](../dto/openai_request_zero_value_test.go)、[数字精度测试](../relay/common/override_test.go)及[自定义工具往返测试](../service/openaicompat/chat_to_responses_test.go)。独立的模拟 HTTP 上游及记录结算额度的 Go overlay 仅用于本地对照，未加入仓库。

```bash
go test -count=1 -run 'TestResponses(ToolSnapshotRecovery|CustomToolIntegrity|InterruptedTools|MultilineToolEvent|RejectsCorruptToolInput|IncompleteMessagesTool|ToolArgumentPrecision|NonStreamPartialTool|NonStreamFailure)$' ./relay/channel/openai
go test -count=1 -run 'TestResponses(ScannerMultilineBoundaries|RejectsUnavailableImageToolBeforeRelay)$' ./relay/helper
go test -count=1 -run 'TestResponses(ToolHistoryTokenInput|RejectsFilteredToolChoice)$' ./dto
go test -count=1 -run 'TestRemoveDisabledFieldsPreservesToolNumbers$' ./relay/common
go test -count=1 -run 'TestCustomToolChatResponsesRoundTrip$' ./service/openaicompat
```

全量 Go 测试覆盖 28 个有测试的包，构建、相关包静态检查和差异检查通过。竞态检测覆盖 `dto`、`relay`、`relay/helper`、`relay/common`、`relay/channel/openai`、`service`、`service/openaicompat` 和 `controller`。首次检测发现视频轮询测试并发读取正在被 GORM 更新的任务对象，改为启动任务前保存预期 ID，未改动视频轮询业务代码。复跑八个包通过。

若线上再次出现 `SyntaxError`，需要同一失败请求的请求 ID、时间、线路、模型、工具 ID、事件顺序和结束原因。可在受控复现时分别对上游增量拼接值、最终快照、客户端实际收到的脚本计算字节长度及 SHA-256，再比较差异。摘要应针对解码后的脚本内容，避免把 JSON 转义或 SSE 换行误判为内容变化。请勿在日志或工单里直接保存脚本、工具执行结果、密钥或完整会话。本轮没有部署生产采样，也没有修改客户端工具宿主开关。
