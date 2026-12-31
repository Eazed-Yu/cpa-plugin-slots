# Credential Slots · 单账号并发

适用于 CLIProxyAPI v8.1.40 的 Linux 原生插件。每个 CPA 进程按 `selected_auth_id` 独立计数，所有模型共享同一凭证的并发名额。默认每个凭证 3 个。支持 CPAMC 的插件配置字段 `max_concurrency`，必须为正整数。

```yaml
plugins:
  enabled: true
  dir: plugins
  configs:
    cpa-slots:
      enabled: true
      max_concurrency: 3
```

在 Linux 上用 Go 1.26.10 和 C 编译器运行 `make build`，将 `dist/cpa-slots.so` 安装到插件目录，合并配置后在请求排空时启动。保留原生选号、亲和、冷却、优先级和权重策略。卸载时排空请求并移除动态库及对应配置即可。无需数据库或管理密钥。

## 计数

- 在 CPA 的 after-auth 回调中原子检查和占用名额。满额时返回凭证级拒绝，CPA 在当前请求允许的候选中继续选择。候选耗尽时可能返回 429 和 Retry-After。已固定凭证的请求未必能换号。不会修改账号状态。
- 同一个执行 ID 的重复回调、同一双工会话后续回合不重复占位。串行重试换凭证时释放旧名额。成功、失败、拒绝或取消的完成回调释放当前名额。异步通知可能略晚于请求结束。降低上限时已有请求正常结束。
- 计量单位是宿主回调覆盖的模型执行。它与上游 TCP 连接数、每分钟请求数、跨进程并发或物理账号总数不同。同一账号的多份认证文件具有独立计数。宿主不提供每次底层传输的同步结束事件，重试与取消期间可能存在短暂的传输重叠。
- 仅覆盖提供执行 ID 和凭证 ID 的回调。未经过拦截器的路径、插件熔断和宿主忽略回调错误时无法保证限制。插件重载会丢失进程内计数。若宿主丢失完成通知，名额可能滞留，先排空再重启。没有超时强制回收，以免放过仍然活跃的长流。

## 管理

使用 CPA 管理鉴权访问 `GET /v0/management/slots/stats`。v8 路径为 `/v8/management/plugin-routes/cpa-slots/slots/stats`，带当前插件的 `X-CPA-Plugin-Generation`。只返回汇总计数，无账号标识。插件不请求正文。

| 字段 | 含义 |
| --- | --- |
| limit / in_flight | 每凭证限制 / 当前总占用 |
| active_credentials / full_credentials | 在用 / 满额凭证数 |
| peak_per_credential | 实例运行期间单个凭证最大占用 |
| admitted / released | 累计占用 / 释放 |
| skipped | 满额跳过次数，包含重试 |
| missing_identity | 缺少执行 ID 或凭证 ID 而放行的回调数 |
