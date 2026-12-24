<div align="center">

![new-api](/web/default/public/logo.png)

# New API

**new-api-plus · 多模型网关与企业线路管理**

[本版特色](#本版特色) · [快速部署](#快速部署) · [配置第一条线路](#配置第一条线路) · [请求追踪与扣费查询](#请求追踪与扣费查询)

</div>

[new-api-plus](https://github.com/mafuchao99/new-api-plus) 基于 [QuantumNous/new-api](https://github.com/QuantumNous/new-api) 二次开发。团队可以把多个上游渠道接入同一个网关，按 API 密钥选择线路，按用户设置价格，并在调用后核对实际线路和费用。

例如，同一个模型可以同时提供「标准」和「专享」两条线路。测试密钥跟随默认的标准线路，生产密钥指定使用专享线路。两个应用可以使用相同的网关地址和模型名，管理员在控制台分别配置上游渠道、优先级和价格。

## 本版特色

| 功能 | 可以做什么 |
| --- | --- |
| 线路管理 | 按模型类别创建线路槽位，每个槽位可设一条默认线路。每条线路可绑定多个渠道，分别设置优先级和权重，也可单独设置非流式请求的优先级。 |
| 密钥选路 | 每把 API 密钥可以跟随默认线路，也可以只为指定槽位选择其他线路。编辑时可预览生效线路，管理员还可锁定线路。支持通过 CSV 批量创建密钥或按名称批量禁用。 |
| 模型广场与专属价格 | 并排比较同一模型在不同线路上的价格和计费方式，支持倍率、按次和表达式计费。管理员可为用户设置全线路倍率，单条线路的专属倍率优先生效。 |
| 性能健康 | 登录后可按线路和模型查看脱敏的成功率、首字延迟、平均耗时和输出速度。支持最近 6 小时、24 小时、3 天和 7 天，也可在模型详情中对比线路。 |
| 流量风控 | 按来源渠道或线路统计单个令牌在时间窗口内的请求数，可区分流式与非流式。规则支持模拟、仅观察、自动切线和定时恢复。已锁定的令牌会跳过自动切线并留下记录。 |
| 消费与调额记录 | 管理员可从模型消费汇总查看各用户明细，按渠道和流式模式筛选使用日志，导出 CSV。用户可查看自己的调额记录。 |
| 上游余额提醒 | 支持定时查询 New API、sub2api 和 DeepSeek 账号余额。配置邮件服务、收件人和账号阈值后，可开启低余额邮件提醒。同一账号在余额恢复前只提醒一次。 |
| 请求追踪与去重 | 对话或生图请求超时后，可用原密钥查询执行和扣费状态。追踪记录有效期内，同一把密钥重复提交相同客户端 ID 会收到 HTTP 409。 |

网关支持 OpenAI Chat Completions、Responses、Claude Messages、Gemini 等接口，以及图像、音频、嵌入和重排序任务。本版还改进了 Codex 和 GPT-6.x 的工具调用、流式输出和用量统计，支持 Responses WebSocket。可用接口取决于所选渠道和模型。

## 快速部署

准备好 Git、Docker Compose 和 OpenSSL。仓库的 [Compose 配置](./docker-compose.yml) 默认启动 `new-api`、PostgreSQL 和 Redis。**请从本仓库构建镜像**。Compose 沿用了上游镜像标签 `calciumion/new-api:latest`，直接拉取该标签会得到上游版本。

首次部署时，在 Bash 中执行以下命令。已有部署请保留原来的 `.env` 和数据库密码。

```bash
git clone https://github.com/mafuchao99/new-api-plus.git && cd new-api-plus && (
  set -eC
  # 为数据库、Redis 和会话分别生成随机值
  umask 077
  for key in POSTGRES_PASSWORD REDIS_PASSWORD SESSION_SECRET; do
    value=$(openssl rand -hex 32)
    printf '%s=%s\n' "$key" "$value"
  done > .env
)
```

默认网关端口为 `3000`，可在 `.env` 中设置 `NEW_API_PORT`。Compose 还将 PostgreSQL 映射到宿主机的 `15432` 端口。仅容器内部访问数据库时，可在启动前移除 `postgres` 服务的 `ports` 配置。更多变量见 [环境配置示例](./.env.example)。

```bash
docker compose config --quiet
docker compose up -d --build
docker compose ps
```

打开 [本地控制台](http://localhost:3000) 完成初始化。若修改了端口，请使用对应地址。

> [!IMPORTANT]
> 新安装默认使用经典前端。请用超级管理员账号进入 **系统设置 → 其他设置 → 系统信息**，点击 **切换到新版前端**。下文的菜单和线路管理功能以新版前端为准。

## 配置第一条线路

1. **接入渠道**。在「渠道」中添加已获授权的上游，填写密钥和支持的模型，测试渠道是否可用。
2. **创建线路**。进入「系统设置 → 计费与支付 → 线路」，创建一个槽位，例如「对话模型」。在该槽位下创建「标准」线路，绑定上一步的渠道，配置模型价格并设为默认线路。
3. **分配密钥**。在「API 密钥」中新建密钥，查看「模型线路策略」中的当前生效线路。需要区分测试和生产时，在同一槽位再建一条「专享」线路，仅为生产密钥指定该线路。
4. **核对结果**。在「模型广场」确认当前账号的价格，用新密钥发起一次调用，再到「使用日志」核对实际线路、模型和扣费。

如需启用自动切线，可先在「流量风控」中选择来源线路和同槽位的目标线路，用「观察模式」检查触发记录，再决定是否开启自动切换。切换只影响该令牌在目标槽位的后续请求。

## 请求追踪与扣费查询

客户端发送同步请求前，先生成并保存一个唯一 ID，随请求头 `X-Oneapi-Client-Request-Id` 一起发送。遇到超时、断线或 502 时，先用**同一把 API 密钥**查询原请求。查询不会再次调用模型。

请先把控制台创建的模型密钥存入环境变量 `API_KEY`，并将 `model` 改为渠道已支持的模型。第一个 curl 请求会实际调用模型，可能产生费用。

```bash
BASE_URL=http://localhost:3000
JOB_ID=$(openssl rand -hex 16)
printf '本次请求 ID 为 %s\n' "$JOB_ID"

curl -sS "$BASE_URL/v1/chat/completions" \
  -H "Authorization: Bearer $API_KEY" \
  -H "X-Oneapi-Client-Request-Id: $JOB_ID" \
  -H 'Content-Type: application/json' \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"你好"}]}'
```

未收到完整结果时，在同一终端用原来的 `JOB_ID` 查询。若需要重试同一次提交，请复用原 ID。

```bash
curl -sS --get "$BASE_URL/v1/requests/status" \
  -H "Authorization: Bearer $API_KEY" \
  --data-urlencode "client_request_id=$JOB_ID"
```

同时查看 `data.status`（执行状态）和 `data.billing_status`（扣费状态）。**`unknown` 不能证明未扣费**，请保留原 ID 供核查。查询只能返回状态，无法补发生成结果。

追踪依赖 Redis 6 及以上版本，多实例需共享 Redis。记录从登记起保留 24 小时，去重仅在记录存在时有效。异步任务、WebSocket 和控制台游乐场不适用。详见[请求状态与重试指南](./docs/request-status.md)。

## 运维与开发文档

- [历史消费修正](./docs/log-corrections.md)介绍如何预览、复核并修正历史缓存计价偏差。修正只更新消费记录和统计，不会自动退回钱包余额。
- [计费表达式说明](./pkg/billingexpr/expr.md)介绍阶梯计价、用量归一化与额度换算。
- [Responses 兼容性审查](./docs/gpt-6-responses-compatibility-review-2026-12-13.md)记录了工具调用、流式事件和用量结算的兼容边界。
- 通用接口可查阅 [New API 中文文档](https://docs.newapi.pro/zh/docs)和[接口文档](https://docs.newapi.pro/zh/docs/api)。本分支的问题请提交到 [new-api-plus 的问题跟踪页](https://github.com/mafuchao99/new-api-plus/issues)。

## 授权与许可

本项目用于已获授权的模型接入、组织内部鉴权、用量统计、成本核算和私有化部署。使用前请确认已取得上游服务授权，并遵守服务条款和适用法律法规。面向公众提供服务时，请了解[《生成式人工智能服务管理暂行办法》](http://www.cac.gov.cn/2023-07/13/c_1690898327029107.htm)等适用要求。

本项目沿用 [GNU Affero 通用公共许可证 v3.0（AGPLv3）](./LICENSE)。上游 [New API](https://github.com/QuantumNous/new-api) 基于 [One API](https://github.com/songquanpeng/one-api)（MIT 许可证）开发。感谢 QuantumNous 和所有贡献者。

根据 [NOTICE](./NOTICE) 中的 AGPLv3 第 7 条附加条款，修改版须标明变更，在相应法律声明及界面显著的关于、法律、页脚或署名位置保留以下署名，并在界面显著位置保留指向[原项目](https://github.com/QuantumNous/new-api)的可见链接。

> Frontend design and development by New API contributors.

第三方许可见 [THIRD-PARTY-LICENSES.md](./THIRD-PARTY-LICENSES.md)。上游商业授权请联系 [support@quantumnous.com](mailto:support@quantumnous.com)。

<details>
<summary>上游 New API 项目资源与鸣谢</summary>

以下徽章、镜像和发布记录属于上游项目。本分支的部署步骤见[快速部署](#快速部署)。

<p align="center">
  <a href="https://raw.githubusercontent.com/Calcium-Ion/new-api/main/LICENSE">
    <img src="https://img.shields.io/github/license/Calcium-Ion/new-api?color=brightgreen" alt="license">
  </a><!--
  --><a href="https://github.com/Calcium-Ion/new-api/releases/latest">
    <img src="https://img.shields.io/github/v/release/Calcium-Ion/new-api?color=brightgreen&include_prereleases" alt="release">
  </a><!--
  --><a href="https://hub.docker.com/r/CalciumIon/new-api">
    <img src="https://img.shields.io/badge/docker-dockerHub-blue" alt="docker">
  </a><!--
  --><a href="https://goreportcard.com/report/github.com/Calcium-Ion/new-api">
    <img src="https://goreportcard.com/badge/github.com/Calcium-Ion/new-api" alt="GoReportCard">
  </a>
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/20180" target="_blank">
    <img src="https://trendshift.io/api/badge/repositories/20180" alt="QuantumNous%2Fnew-api | Trendshift" style="width: 250px; height: 55px;" width="250" height="55"/>
  </a>
  <br>
  <a href="https://hellogithub.com/repository/QuantumNous/new-api" target="_blank">
    <img src="https://api.hellogithub.com/v1/widgets/recommend.svg?rid=539ac4217e69431684ad4a0bab768811&claim_uid=tbFPfKIDHpc4TzR" alt="Featured｜HelloGitHub" style="width: 250px; height: 54px;" width="250" height="54" />
  </a><!--
  --><a href="https://www.producthunt.com/products/new-api/launches/new-api?embed=true&utm_source=badge-featured&utm_medium=badge&utm_campaign=badge-new-api" target="_blank" rel="noopener noreferrer">
    <img src="https://api.producthunt.com/widgets/embed-image/v1/featured.svg?post_id=1047693&theme=light&t=1769577875005" alt="New API - All-in-one AI asset management gateway. | Product Hunt" style="width: 250px; height: 54px;" width="250" height="54" />
  </a>
</p>

[上游源码](https://github.com/QuantumNous/new-api.git) · [上游问题反馈](https://github.com/Calcium-Ion/new-api/issues) · [上游发布记录](https://github.com/Calcium-Ion/new-api/releases) · [容器镜像](https://github.com/users/Calcium-Ion/packages/container/package/new-api) · [![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/QuantumNous/new-api)

- [new-api-key-tool](https://github.com/Calcium-Ion/new-api-key-tool) 用于查询密钥额度。
- [new-api-horizon](https://github.com/Calcium-Ion/new-api-horizon) 是 New API 的高性能优化版。
- 上游[宝塔面板安装指南](./docs/installation/BT.md)中的应用名为 **New-API**。上游文档中 `PYROSCOPE_APP_NAME` 和 `HOSTNAME` 的默认值均为 `new-api`。
- 感谢 [JetBrains](https://www.jetbrains.com/?from=new-api) 为上游项目提供开源开发许可证。

<p align="center">
  <a href="https://trendshift.io/repositories/8227" target="_blank">
    <img src="https://trendshift.io/api/badge/repositories/8227" alt="Calcium-Ion%2Fnew-api | Trendshift" style="width: 250px; height: 55px;" width="250" height="55"/>
  </a>
</p>

[![Star History Chart](https://api.star-history.com/svg?repos=Calcium-Ion/new-api&type=Date)](https://star-history.com/#Calcium-Ion/new-api&Date)

</details>

<div align="center">

### 💖 感谢使用 New API

<sub>Built with ❤️ by QuantumNous</sub>

</div>
