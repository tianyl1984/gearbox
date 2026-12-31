# aria2 下载任务

直接运行 `gearbox aria2` 加操作选项。用户要求在 aria2 服务器下载链接，或提到磁力链接、种子文件或 GID 时使用 aria2。中转下载、获取中转直链或将中转文件保存到本地用 [tunnel](tunnel.md)。阿里云盘的云盘路径和传输任务由 [aliyunpan](aliyunpan.md) 管理。清理前若服务指代不明，先明确目标。

## 新增下载

```sh
gearbox aria2 --add "https://example.com/file.zip"
gearbox aria2 --torrent "./示例 文件.torrent"
```

每次提交一个下载。HTTP、HTTPS、FTP 和磁力链接用 `--add`。本地种子用 `--torrent`，传运行 Gearbox 的机器上可读的 `.torrent` 文件路径。CLI 上传文件内容，服务器在默认目录后台下载。链接或路径作为单个参数原样传入，保留特殊字符，不在回复中展示签名参数或密钥。

提交后 CLI 按 GID 回读一次。报告任务 `gid`、名称 `name`、状态 `status` 和保存目录 `save_to`。刚提交时文件名可能尚未获取，后续查进度时复用 GID，避免重新提交。

## 查询进度

```sh
gearbox aria2 --list
gearbox aria2 --status 0123456789abcdef
```

`--list` 自动翻页并按活动、等待、已停止的顺序列出任务。保留 `index` 供用户选择。用户说「查看第 2 项」时，从已展示的列表中取该项的完整 16 位 `gid` 传给 `--status`。跨次查询用 GID 跟踪任务。

- `active` 表示活动中，`seeder: true` 表示做种中。`waiting` 表示排队，`paused` 表示已暂停。`complete`、`error` 和 `removed` 分别表示已完成、失败和已移除。失败时报告可用的 `error_code`。
- 总量已知时按 `bytes_done / bytes_total` 计算进度。总量为 0 时按状态和已下载字节数报告。`speed` 单位为字节/秒。
- 磁力链接的元数据任务可能先完成。若出现 `followed_by`，按其中的 GID 查询后续任务，再报告实际文件的下载进度。

## 清理已完成记录

用户只想预览时运行 `gearbox aria2 --clear --dry-run`，根据 `candidates` 报告名称、GID 和数量。

用户要求清理所有已完成的 aria2 记录时运行 `gearbox aria2 --clear`，按 `removed` 报告实际清理数量。清理以执行时查询到的 `complete` 记录为准，保留下载文件和其他状态的任务，包括正在做种、失败及已移除的记录。用户只指定部分任务时，说明当前清理范围，避免执行全量清理。

## 配置与错误

CLI 自动读取 `~/.config/gearbox/config.json` 的 `aria2` 配置。`host` 填 HTTP(S) JSON-RPC 地址，例如 `http://127.0.0.1:6800/jsonrpc`。`token` 填服务端的 RPC 密钥，省略 `token:` 前缀。未启用密钥时留空。无需在对话中索取或展示密钥。

退出码为 1 时读取标准错误中的 `code` 和 `error`。遇到 `config_error` 或 `auth_failed` 时提示核对地址和密钥。`not_found` 时用 `--list` 核对 GID。`write_unconfirmed` 表示操作可能已生效，先查询列表或重新预览剩余记录，避免直接重试。
