# GPT-6.x 与 GPT-6.3 Astra 协议兼容性审查

- 审查日期为 2026-12-13（Asia/Shanghai）。
- new-api 基线为 `666e631718894e2e9c79c9ce41605d1531c75956`，审查范围包括该提交及其上下游调用链。
- 对照版本为 [sub2api v0.2.29](https://github.com/Wei-Shaw/sub2api/tree/v0.2.29)，提交为 `b0d97176144fddc6e860a011bb43e10397650165`。
- 本文记录审查结果与处理结论。第 01–08 项已完成修复并通过本地回归测试，第 09、10 项经评估后决定保持现状（见文末「修复记录与决策说明」）。

## 结论与处理顺序

普通 Responses 请求已经能保留 GPT-6.3 的持久推理字段。最需要先处理的是 **工具调用选错接口、采样字段清理不完整、推理档位校验缺失**。还有两类问题可能在请求成功时被忽略，即推理偏好在转换中丢失，以及日志未反映会话中途切换的模式。

| 编号 | 优先级 | 触发条件 | 原影响 | 状态 |
| --- | --- | --- | --- | --- |
| 01 | P0 | Chat 携带工具，未命中转 Responses 策略 | 工具请求仍发往 Chat | 已修复 |
| 02 | P0 | 请求包含 `top_logprobs` 或日志概率相关的 `include` 项 | 部分不兼容字段仍发往上游 | 已修复 |
| 03 | P0 | Astra 使用 `none` 或 `minimal` | 未提前拒绝，`none` 还会保留部分采样参数 | 已修复 |
| 04 | P1 | 模型后缀与请求体显式档位冲突 | 持久推理可能被改成固定档位 | 已修复 |
| 05 | P1 | 会话使用 `configuration_update` | 日志仍记录顶层档位 | 已修复 |
| 06 | P1 | Codex Compact 使用推理后缀 | 发往上游的模型名仍带后缀 | 已修复 |
| 07 | P1 | Messages 指定 `output_config.effort` | 经 OpenAI 兼容路径转换后丢失 | 已修复 |
| 08 | P2 | 带供应商前缀、非标准拼写或相似模型名 | 兼容规则漏用或误用 | 已修复 |
| 09 | P2 | 开启全局或渠道请求体透传 | 适配器中的规则不执行 | 不修复（保持透传语义） |
| 10 | 部署前核对 | 只配置基础模型，客户端使用后缀名 | 可能在选渠或价格检查时失败 | 不修复（维持手动定价与权限边界） |

P0 建议在开放相关流量前解决。P1 涉及特定客户端和端点，若实际使用 Codex 持久推理、Compact 或 Claude Code，应一并验证。P2 涉及旧配置的兼容性，建议单独评估。

**验证边界**：本次运行了本地 Go 测试，另用临时 Go 程序调用转换器、序列化结果并检查默认配置。未向真实 OpenAI 或 Codex 上游发请求，也未读取生产环境渠道、价格或用户配置。模型能力以参考版本的代码和测试为依据，文中可能出现的上游错误属于风险判断。部分问题来自既有转换链路，不能全部归因于本次提交。

## 已覆盖的行为

- [请求 DTO](../dto/openai_request.go#L844) 使用原始 JSON 保留 `input`、`tools`，新增的 [Reasoning.Experimental](../dto/openai_request.go#L1039) 能保留 `reasoning.experimental.persistent.deadline`。已有 [DTO 回归测试](../dto/openai_codex_request_test.go#L63) 覆盖 `clock`、`configuration_update` 和深拷贝后的序列化。
- [OpenAI Chat 转换](../relay/channel/openai/adaptor.go#L314) 已处理常规 GPT-6 请求的 `max_tokens` 到 `max_completion_tokens` 转换，以及首条 `system` 消息到 `developer` 的转换。
- [推理后缀解析](../setting/reasoning/suffix.go#L30) 支持标准的 `gpt-6.3-astra-2026-12-11-max`，去掉 `-max` 后保留日期。已有的[后缀测试](../setting/reasoning/suffix_test.go#L9)覆盖了 `gpt-5.1-codex-max` 和 `qwen-max` 等真实模型名。
- [Codex 普通 Responses 转换](../relay/channel/codex/adaptor.go#L94) 补齐 `instructions`，设置 `store=false`，清除 `max_output_tokens`、`temperature` 和 `top_p`。Compact 有独立的字段约定。

## 复现环境

下文示例均为 POST 请求体。建议将测试渠道指向可记录请求的本地模拟上游，使用测试凭据，检查最终请求路径、JSON、调用次数和消费日志。对比转换结果时先关闭全局与渠道透传，清空参数覆盖，并为测试使用的完整模型名配置渠道和价格。第 09、10 项分别改变这些前提。

排查时可以按请求经过的顺序定位。

1. [分发中间件](../middleware/distributor.go#L106)与[线路筛选](../service/route_line_select.go#L278)处理模型权限和选渠。Compact 入口还会为内部模型名添加 [`-openai-compact`](../middleware/distributor.go#L474)。
2. [控制器](../controller/relay.go#L154)在转发前检查价格并计算预扣。若请求在这里失败，适配器没有机会拆分推理后缀。
3. [模型映射](../relay/helper/model_mapped.go#L16)解析渠道重定向。模型能力应以本次尝试实际使用的上游模型为准，用户提交的公开模型名仍用于追踪原始请求。
4. [Chat](../relay/compatible_handler.go#L73)、[Messages](../relay/claude_handler.go#L135) 和 [Responses](../relay/responses_handler.go#L58) 各自选择转换或透传路径。原生 Responses 在适配后应用参数覆盖，[Chat 转 Responses](../relay/chat_completions_via_responses.go#L72) 在协议转换前应用覆盖。只测试适配器无法证明最终出站请求正确。

## 01 · 携带工具的 Chat 请求仍可能走 Chat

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

[默认配置](../setting/model_setting/global.go#L48)关闭协议转换。[策略判断](../service/openaicompat/policy.go#L5)还要求渠道和模型正则均匹配，[调用方](../relay/compatible_handler.go#L77)传入的是原始模型名。即使管理员配置了匹配 GPT-6.3 的正则，`public` 映射到 `gpt-6.3-astra` 时仍可能漏掉。临时验证中默认策略返回 `false`，Chat 转换结果保留了工具定义。

参考版本的[模型能力判断](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/openai/constants.go#L359)与[原生 Chat 限制](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_gateway_chat_completions_raw.go#L98)区分以下情况。

| 上游模型 | 有非空 `tools` 或 `functions` 时的参考行为 |
| --- | --- |
| GPT-6.1 Sol / Terra、GPT-6.2 Sol / Astra、GPT-6.3 Astra | 需要 Responses |
| GPT-6 Sol / Luna | 推理档位不是 `none` 时需要 Responses |

**建议与验收**：在非透传模式下，根据映射后的模型和渠道能力选择接口。支持 Responses 时复用现有转换链，并把结果转换回客户端请求的格式。仅支持 Chat 时返回可读的 400，不发送已知不兼容的请求。普通无工具请求继续遵循原策略。

单独测试旧式 `functions` 和 `function_call`。[当前转换器](../service/openaicompat/chat_to_responses.go#L288)主要读取 `req.Tools`。若尚未支持旧式字段的等价转换，应明确拒绝，避免转换后静默丢失函数定义。流式和非流式都需检查工具名称、参数、调用 ID 和工具结果的对应关系。

## 02 · 采样字段只清理了一部分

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

**建议与验收**：统一检查 [Chat](../relay/channel/openai/adaptor.go#L337)、[OpenAI Responses](../relay/channel/openai/adaptor.go#L608) 与 [Codex Responses](../relay/channel/codex/adaptor.go#L120)。在模型不接受采样参数时移除相关字段及所有重复的 `message.output_text.logprobs`，保留其他 `include` 项及其顺序。Codex 继续遵守自己的字段约定。增加反例，确认允许采样的模型仍能保留显式的 `temperature: 0`、`top_p: 0` 等值。

## 03 · 推理档位需要按具体模型校验

**复现**：以下两个 `/v1/responses` 请求均能通过本地适配器。

```json
{"model":"gpt-6.3-astra-none","input":"hi","temperature":0.5,"top_p":0.7}
```

```json
{"model":"gpt-6.3-astra","input":"hi","reasoning":{"effort":"minimal"}}
```

第一例在 OpenAI 路径被改成 `reasoning.effort="none"`，采样参数也被保留。第二例仍带 `minimal`。当前 [GPT-6 判断](../dto/openai_request.go#L226)只能识别家族，无法表达各型号之间的差异。

| 具体模型 | `none` | `minimal` | 参考实现接受的常规推理档位 |
| --- | --- | --- | --- |
| GPT-6 Sol / Luna | 允许 | 本次未确认 | `low`、`medium`、`high`、`xhigh`、`max` |
| GPT-6.1 Terra | 允许 | 拒绝 | 同上 |
| GPT-6.1 Sol、GPT-6.2 Sol / Astra、GPT-6.3 Astra | 拒绝 | 拒绝 | 同上 |

依据为 [sub2api 档位校验](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/openai/constants.go#L365)与[原生 Responses 测试](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_gpt63_test.go#L363)。表中未列出的型号和取值需单独核对，避免直接套用全家族限制。

**建议与验收**：覆盖 Chat 的 `reasoning_effort`、Responses 的 `reasoning.effort`、Messages 的 `output_config.effort` 和模型后缀。对映射后明确不支持的档位返回 400，提示可用值，不重试、不调用上游。使用日期快照、公有别名和原始模型名各测一次。**GPT-6.3 Codex 的 `disabled` 表示持久推理，不能当成 `none` 处理。**

## 04 · 推理后缀覆盖显式偏好

**复现**：向普通 `/v1/responses` 提交以下请求。

```json
{"model":"gpt-6.3-astra-max","input":"hi","reasoning":{"effort":"disabled"}}
```

[OpenAI](../relay/channel/openai/adaptor.go#L594) 和 [Codex](../relay/channel/codex/adaptor.go#L103) 都把出站模型改为 `gpt-6.3-astra`，同时把 `disabled` 改成了 `max`。这会改变客户端要求的推理模式。[Chat](../relay/channel/openai/adaptor.go#L324) 也会直接覆盖显式 `reasoning_effort`。

**建议与验收**：建议把后缀视为缺省值。剥离已识别的后缀后，仅在请求未显式指定档位时填入推导值。若某些渠道把后缀作为强制策略，应明确配置冲突处理方式，保留管理员有意设置的覆盖规则。该优先级是本项目的设计建议。

至少覆盖“只有后缀”“只有显式值”“两者冲突”“管理员强制覆盖”四种组合。核对最终模型、档位和日志，同时检查 `summary`、`mode`、`context`、`experimental` 均未被整个替换。

## 05 · 会话中途切换推理模式后，日志仍显示旧值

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

## 06 · Codex Compact 在解析推理后缀前返回

**复现**：通过 Codex 渠道向 `/v1/responses/compact` 提交以下请求，并与普通 `/v1/responses` 对比。

```json
{"model":"gpt-6.3-astra-max","input":[{"role":"user","content":"hi"}]}
```

[Compact 内部后缀](../setting/ratio_setting/compact_suffix.go#L5)和推理后缀承担不同用途。[模型映射](../relay/helper/model_mapped.go#L23)先处理内部的 `-openai-compact`，随后 [Codex 适配器](../relay/channel/codex/adaptor.go#L100)在解析 `-max` 前返回。临时调用该适配器时，Compact 出站模型仍为 `gpt-6.3-astra-max`，普通请求则为 `gpt-6.3-astra`。

**建议与验收**：在 Compact 提前返回前完成模型后缀解析和日志赋值，保留 Compact 独立的字段处理。两种端点均应正确识别 `-max`，并按第 04 项保留显式档位。保留内部 Compact 选渠与定价标识，避免把内部后缀发往上游。复查 [Compact 字段测试](../relay/responses_handler_test.go#L11)，确保 Codex 的 `tools`、`reasoning`、`text` 不丢失，也不把这些专用字段无条件加到 OpenAI Compact 请求。

## 07 · Messages 转 OpenAI 丢失推理档位

**复现**：向 `/v1/messages` 发送以下请求，选择 OpenAI 渠道，分别关闭和开启匹配该模型的 Chat 转 Responses 策略。

```json
{
  "model": "gpt-6.3-astra",
  "messages": [{"role": "user", "content": "hi"}],
  "max_tokens": 200,
  "output_config": {"effort": "max"}
}
```

[ClaudeToOpenAIRequest](../service/convert.go#L35) 只在 OpenRouter 分支读取 `GetEfforts()`。普通 OpenAI 分支没有生成 `reasoning_effort`。继续调用 [Chat 转 Responses](../service/openaicompat/chat_to_responses.go#L394) 时也没有可供转换的值。两步的序列化结果都缺少客户端要求的 `max`。

**建议与验收**：在目标模型支持时，显式映射 `output_config.effort`。Chat 出站应带 `reasoning_effort="max"`，Responses 出站应带 `reasoning.effort="max"`。检查有无后缀、模型映射、`thinking.type="disabled"` 和冲突输入。参考版本将 Anthropic 的关闭思考语义映射为 `none`，再按模型能力校验，不能直接映射为 Codex 持久推理的 `disabled`。参见 [Anthropic 转 Responses](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/apicompat/anthropic_to_responses.go#L469)。

## 08 · 模型识别过宽，又遗漏部分别名

[模型家族识别](../dto/openai_request.go#L226)使用 `gpt-6` 前缀，[后缀解析](../setting/reasoning/suffix.go#L30)则对原始字符串做区分大小写的匹配。两处对模型名的处理并不一致。

| 输入 | 当前行为 | 建议验收结果 |
| --- | --- | --- |
| `gpt-6.3-astra-2026-12-11-max` | 正确解析 | 保留日期，推导 `max` |
| `openai/gpt-6.3-astra-max` | 实测 OpenAI Responses 保留了 `-max` 和 `temperature` | 按已知模型匹配能力，按渠道约定保留或处理供应商前缀 |
| `GPT_6.3_ASTRA` | 未匹配家族 | 在明确支持该别名的路径识别 |
| `gpt-60-custom` | 误匹配 GPT-6 | 不触发 GPT-6 规则 |
| `gpt-5.1-codex-max`、`qwen-max` | 保留真实模型名 | 维持现状 |

**建议**：为能力判断生成规范化的匹配名称，保留原始请求名、渠道映射名和日期快照。用明确的模型边界匹配已知型号，避免全局替换自定义部署名。参考 [GPT63ModelID](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/pkg/openai/constants.go#L264) 和[快照、别名测试](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_gpt63_test.go#L242)。

## 09 · 开启请求体透传后，兼容处理不生效

**复现条件**：重复第 02、03 项，分别只开启全局 `pass_through_request_enabled` 和只开启渠道 `pass_through_body_enabled`，检查实际发出的请求体。

[Chat 透传](../relay/compatible_handler.go#L97)读取原始请求体。[Responses 透传](../relay/responses_handler.go#L69)对普通 Responses 另有图像生成工具过滤，但不会执行本次适配器新增的后缀拆分、档位处理和采样字段清理。参考版本的[原生、映射和透传测试](https://github.com/Wei-Shaw/sub2api/blob/v0.2.29/backend/internal/service/openai_gpt63_test.go#L363)对这些路径设置了统一预期。

**建议与验收**：先明确站点对透传的承诺。依赖现有行为的渠道应保留默认语义。若提供可选的 GPT 兼容处理，只操作明确指定的字段，保留未知扩展字段、显式零值、历史输入及既有工具过滤行为。测试全局、渠道、均关闭三种组合，并检查原始请求名与映射模型名不同时的出站结果。

## 10 · 默认模型目录、选渠与定价需要联合检查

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

## 回归检查与实施顺序

### 已运行的本地检查

在 new-api 仓库根目录执行以下命令可复查当前测试。审查时有测试的包均通过，`service/openaicompat` 没有独立测试文件。临时转换验证没有加入仓库，以下命令不覆盖本文全部复现情形。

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

### 已修复项（01–08）

1. **01 · Chat / Messages 携带工具调用自动路由 Responses**
   - 在 [dto/gpt6.go](../dto/gpt6.go) 新增 `RequiresResponsesForToolCalls`、`HasChatToolDefinitions`、`HasLegacyFunctions`、`HasClaudeToolDefinitions`，精确区分必须走 Responses 的型号（GPT-6.1 Sol/Terra、GPT-6.2 Sol/Astra、GPT-6.3 Astra）与仅非 `none` 档位需要 Responses 的型号（GPT-6 Sol/Luna）。
   - 在 [relay/chat_completions_via_responses.go](../relay/chat_completions_via_responses.go)、[relay/compatible_handler.go](../relay/compatible_handler.go) 与 [relay/claude_handler.go](../relay/claude_handler.go) 统一路由判断：全局策略同时匹配原始模型名与映射后的 `UpstreamModelName`；非透传模式下，遇到必须走 Responses 的 GPT-6 工具请求时，对 OpenAI / Azure / Codex 渠道自动转走 `chatCompletionsViaResponses` 并将响应转换回客户端格式，对不支持 Responses 的纯 Chat 渠道（排除 OpenRouter）直接返回 HTTP 400 + `SkipRetry`。
   - 在 [service/openaicompat/chat_to_responses.go](../service/openaicompat/chat_to_responses.go) 中明确拒绝旧式 `functions`/`function_call`（返回 400，避免转换时静默丢失函数定义），并在 `reasoning_effort="none"` 时不再强行设置 `summary="detailed"`。
2. **02 · 完整清理采样与 logprobs 字段**
   - 在 [dto/gpt6.go](../dto/gpt6.go) 新增 `StripGPT6ResponsesLogprobsInclude`，移除 `include` 中所有 `message.output_text.logprobs` 并保留其余项与顺序。
   - 在 [relay/channel/openai/adaptor.go](../relay/channel/openai/adaptor.go)（Chat 与 Responses）和 [relay/channel/codex/adaptor.go](../relay/channel/codex/adaptor.go) 同步清理 `top_logprobs` 及 Responses `include` 中的 `message.output_text.logprobs`；允许采样的场景（如 `gpt-6-sol` 使用 `none`）仍保留显式 `0` 值。
3. **03 · 按具体 GPT-6 型号前置校验推理档位**
   - 在 [dto/gpt6.go](../dto/gpt6.go) 实现 `ValidateGPT6ReasoningEffort`：对 `gpt-6.3-astra`、`gpt-6.2-sol/astra`、`gpt-6.1-sol` 拒绝 `none` 与 `minimal`，对 `gpt-6.1-terra` 拒绝 `minimal` 并允许 `none`，同时显式放行 GPT-6.3 Codex 持久推理 wire 值 `disabled`。
   - 校验失败直接返回 HTTP 400 + `SkipRetry`，不触发渠道重试或上游调用。
4. **04 · 推理后缀改为缺省值，避免覆盖显式配置**
   - [relay/channel/openai/adaptor.go](../relay/channel/openai/adaptor.go) 与 [relay/channel/codex/adaptor.go](../relay/channel/codex/adaptor.go) 在剥离已识别后缀时，仅在请求体未显式指定 `effort` 且未配置 `reasoning.experimental.persistent` 时写入推导值，完整保留 `summary`、`mode`、`context`、`experimental`。
5. **05 · `configuration_update` 与持久推理准确记录到消费日志**
   - 在 [dto/gpt6.go](../dto/gpt6.go) 实现只读解析 `ResolveResponsesEffectiveReasoningEffort`：按序扫描最后一条包含有效推理档位的 `configuration_update`（忽略尾部空项或未知值，不修改 `input` 原文以免破坏提示词缓存），并识别 `reasoning.experimental.persistent` 与 GPT-6.3 `disabled`，将本轮生效状态（如 `persistent` 或切换后的 `high`）写入 `RelayInfo.ReasoningEffort`。
6. **06 · Codex Compact 在提前返回前完成推理后缀解析与校验**
   - 在 [relay/channel/codex/adaptor.go](../relay/channel/codex/adaptor.go) 将模型后缀解析、档位校验和日志赋值提前到 `if isCompact` 之前，确保 Compact 出站模型名不再携带 `-max` 等后缀，同时保留 Compact 独立字段约定（不强制改写 `store=false`）。
7. **07 · `/v1/messages` 转 OpenAI 透传推理档位**
   - 在 [service/convert.go](../service/convert.go) 非 OpenRouter 分支中，将 `thinking.type="disabled"` 优先映射为 `reasoning_effort="none"`（不映射为 Codex 持久推理 `disabled`），其余情况透传 `output_config.effort` 到 `reasoning_effort`，下游 Chat 与 Chat 转 Responses 均可正确接收并校验。
8. **08 · 收紧模型识别边界并兼容供应商前缀与别名**
   - 在 [dto/gpt6.go](../dto/gpt6.go) 与 [setting/reasoning/suffix.go](../setting/reasoning/suffix.go) 统一使用规范化匹配（兼容 `openai/` 前缀、大小写与下划线如 `GPT_6.3_ASTRA`、以及 `YYYY-MM-DD` 日期快照），按版本边界严格区分 `gpt-6` 与 `gpt-60-custom`，继续保留 `gpt-5.1-codex-max`、`qwen-max` 等真实模型名，并在 OpenAI Chat 适配层跳过 OpenRouter 分支。

### 不修复项及原因（09、10）

* **09 · 请求体透传模式（`pass_through_request_enabled` / `pass_through_body_enabled`）保持现状**
  - **原因**：在本项目中，开启请求体透传的明确语义就是“跳过协议转换、字段删改与适配逻辑，将原始请求体原样转发给上游”。已有依赖透传的渠道默认信任该行为；若在透传路径强行改写模型名、删除采样字段或拦截参数，既违背透传本身的契约，也容易对定制上游或扩展字段引入不可预期副作用。需要自动兼容清理的渠道保持默认的非透传模式即可。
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
