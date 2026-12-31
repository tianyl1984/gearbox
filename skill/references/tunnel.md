# 文件中转下载

用户要求中转 HTTP(S) 链接、获取中转直链或把中转文件保存到本地时使用 `gearbox tunnel`。CLI 读取 `~/.config/gearbox/config.json` 的 `tunnel.host` 和 `tunnel.token`，分别填写 Worker 地址和 API 令牌，省略 `/api` 和 `Bearer` 前缀。无需在对话中索取或展示令牌。

## 提交与跟踪

```sh
gearbox tunnel --add "https://example.com/file.zip"
gearbox tunnel --list
gearbox tunnel --status 2572f232-6338-43e0-87f6-7246cddc9a14
```

将完整源地址作为一个参数传入。提交后 CLI 回读一次，保留返回的 `task_id`，后续命令都用它替换示例 ID。只要求添加任务时报告 ID 和当前状态。用户需要最终文件或直链时，间隔查询同一个 ID，避免重复提交。

用户要查看所有任务或找回任务 ID 时运行 `gearbox tunnel --list`。CLI 自动翻页，按创建时间倒序返回所有状态的文件和镜像任务。保留 `index`、`task_id`、类型 `type`、文件名、状态和进度，`created_at` 为 Unix 毫秒。用户指定序号时，从已展示的列表取对应的 `task_id`。旧版 Worker 返回满 200 条且缺少分页信息时，提示升级 Worker 后重查。

- `queued` 表示排队，`dispatched` 表示已下发，`running` 表示执行中。按 `stage` 和 `bytes_done` 报告当前阶段进度，仅在 `bytes_total` 大于 0 时计算百分比。
- `success` 表示可获取文件。`failed`、`canceled` 时停止查询并报告可用的 `error`，省略签名参数等敏感信息。

## 取直链或保存到本地

```sh
gearbox tunnel --url 2572f232-6338-43e0-87f6-7246cddc9a14
gearbox tunnel --download 2572f232-6338-43e0-87f6-7246cddc9a14
gearbox tunnel --download 2572f232-6338-43e0-87f6-7246cddc9a14 --output "./示例 文件.zip"
```

需要直链时返回 `download_url`。需要本地文件时直接用 `--download`，无需先取直链。默认保存在当前目录，指定 `--output` 时传入包含文件名的路径，父目录需存在。报告实际保存的 `path` 和字节数 `size`。遇到 `conflict` 时保留原文件，改用未占用的路径。

## 删除任务

```sh
gearbox tunnel --delete 2572f232-6338-43e0-87f6-7246cddc9a14 --dry-run
gearbox tunnel --delete 2572f232-6338-43e0-87f6-7246cddc9a14
```

预览时核对 `task_id`、`filename` 和 `status`。仅在用户要求删除该任务时执行删除。Worker 会尝试取消在途任务，删除记录后保留对象存储中的文件和本地副本。根据 `changed` 报告是否已确认删除。

退出码为 1 时读取标准错误中的 `code` 和 `error`。遇到 `task_not_ready` 时稍后再查状态，`not_found` 时核对 ID。`write_unconfirmed` 表示写入可能已生效，有 ID 时先用 `--status` 核对，否则用 `--list` 查看任务列表，避免重复提交。
