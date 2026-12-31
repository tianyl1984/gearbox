# Gearbox

Gearbox 是一个 Go 命令行工具。命令格式为 `gearbox 业务 [模块] --操作 数据`，每个业务自行决定是否需要模块。

## 安装

### 交给 Agent 安装

复制下面这句话给你的 Agent。

```text
请从 https://github.com/tianyl1984/gearbox/releases/latest/download/gearbox-skill.zip 下载 Gearbox Skill，先将 gearbox 文件夹完整安装到你的用户级 Skills 目录，再按正式目录中的 SKILL.md 执行安装脚本，显式传入该目录的绝对路径，最后用 gearbox --version 验证 CLI 和 Skill 版本一致。
```

安装脚本根据发布包中 `SKILL.md` 的 `metadata.version` 下载同版 CLI，自动选择 x64 或 ARM64，并配置用户级 PATH。脚本仅在 `~/.config/gearbox/install.json` 记录一个 `skill_dir` 路径。请传入正式安装的 `gearbox` 目录，临时解压目录会被拒绝。

手动安装时，在正式的 `gearbox` 目录中执行对应命令。

| 平台 | 安装命令 | CLI 安装位置 |
|---|---|---|
| macOS | `/bin/bash ./scripts/install.sh --skill-dir "$(pwd -P)"` | `~/.local/bin/gearbox` |
| Windows PowerShell 5.1+ | `& .\scripts\install.ps1 -SkillDir (Get-Location).Path` | `%LOCALAPPDATA%\Programs\Gearbox\gearbox.exe` |

从 `v0.0.3` 或更早版本迁移时，待新版 Release 包含 `gearbox-version.json` 后，按上面的提示词重新安装一次即可切换更新方式。若移动了 Skill 目录，在新目录重新执行安装命令即可。

### 从源码安装

使用 Go 1.22 或更高版本，在项目根目录执行以下命令。确保 `~/.local/bin` 已加入 `PATH`。

```sh
GOBIN="$HOME/.local/bin" go install .
gearbox --help
```

也可以直接在项目中运行 `go run . driller rule --search aaa`。本地源码构建的 CLI 版本默认为 `dev`，不会安装或登记 Skill。

## 查看版本与更新

```sh
gearbox --version
gearbox update
```

`gearbox --version` 仅读取本地信息，输出如 `{"cli":"v1.2.3","skill":"v1.2.3"}`。未登记、路径失效或 Skill 缺少有效版本时，`skill` 为 `unknown`。

从 Skill 目录之外执行 `gearbox update`。命令会下载最新 Release 的 [gearbox-version.json](https://github.com/tianyl1984/gearbox/releases/latest/download/gearbox-version.json)，无需 GitHub 令牌或 REST API。若 CLI 或 Skill 版本不同，命令会按文件中的同一个 Tag 下载当前平台的 CLI 和通用 Skill，分别核对 SHA-256，再替换当前执行的 CLI 和整个已登记的 Skill 目录。请将个人文件保存在该目录之外。更新不会读写业务配置 `config.json`。

```json
{
  "changed": true,
  "before": {"cli": "v1.2.2", "skill": "v1.2.2"},
  "after": {"cli": "v1.2.3", "skill": "v1.2.3"}
}
```

若两个组件均为最新版，返回 `changed: false` 并跳过两个 ZIP 的下载。版本文件缺失、下载失败或校验失败时保留原安装，替换或回读失败时会尝试回滚。也可以直接告诉 Agent「请执行 gearbox update 更新 Gearbox，重新读取 SKILL.md 并报告两个组件的版本变化」。

## 配置服务

首次查询会在 `~/.config/gearbox/config.json` 创建权限为 `0600` 的模板。只需填写要使用的业务。已有配置会原样保留，接入新服务时在顶层添加对应的配置即可。

```json
{
  "driller": {
    "host": "https://driller.example.com",
    "token": "xxx"
  },
  "aliyunpan": {
    "host": "http://127.0.0.1:8080",
    "token": "xxx"
  },
  "aria2": {
    "host": "http://127.0.0.1:6800/jsonrpc",
    "token": ""
  },
  "tunnel": {
    "host": "https://tunnel.example.com",
    "token": "xxx"
  }
}
```

- `driller.host` 填 Worker 地址，`driller.token` 填 Worker 的 API 令牌。
- `aliyunpan.host` 填 `aliyunpan webui` 服务地址，远程访问建议使用 HTTPS。`aliyunpan.token` 填服务启动时设置的 `ALIYUNPAN_WEBUI_API_TOKEN` 值。该令牌与网页登录口令分开配置。服务端还需要登录阿里云盘账号。
- `tunnel.host` 填文件中转 Worker 地址，`tunnel.token` 填 Worker 的 `authdata` 中 `api-token` 的一个令牌。
- Driller、阿里云盘和文件中转的地址都省略 `/api/...`，令牌都省略 `Bearer` 前缀。
- `aria2.host` 填 [aria2 JSON-RPC](https://aria2.github.io/manual/en/html/aria2c.html#rpc-interface) 的 HTTP(S) 地址。只填主机和端口时自动补上 `/jsonrpc`，使用反向代理时填写完整路径。`aria2.token` 填服务端 `--rpc-secret` 的值，省略 `token:` 前缀。未设置密钥时留空。远程连接建议使用 HTTPS 并设置密钥。

## 文件中转下载

用 `gearbox tunnel` 将 HTTP(S) 地址提交给文件中转 Worker。远端进程下载源文件并上传到对象存储，成功后可以获取直链或把文件保存到运行 Gearbox 的机器。

```sh
gearbox tunnel --help
gearbox tunnel --add "https://example.com/file.zip"
```

提交后立即回读一次任务，返回如下 JSON。后续操作请换成上一步返回的 `task_id`，无需重复提交。

```json
{
  "task_id": "2572f232-6338-43e0-87f6-7246cddc9a14",
  "status": "queued",
  "filename": "",
  "stage": "",
  "bytes_done": 0,
  "bytes_total": 0
}
```

```sh
gearbox tunnel --list
gearbox tunnel --status 2572f232-6338-43e0-87f6-7246cddc9a14
gearbox tunnel --url 2572f232-6338-43e0-87f6-7246cddc9a14
gearbox tunnel --download 2572f232-6338-43e0-87f6-7246cddc9a14
gearbox tunnel --download 2572f232-6338-43e0-87f6-7246cddc9a14 --output "./本地副本.zip"
```

- `--list` 自动翻页，按创建时间从新到旧列出所有状态的中转任务，空列表返回 `[]`。每项包含单个任务的状态和进度，另有从 1 开始的 `index`、任务类型 `type`（`url` 或 `docker`）和创建时间 `created_at`（Unix 毫秒）。后续操作使用对应的 `task_id`。列表省略源地址和下载直链。
- 旧版 Worker 最多返回 200 条。若返回满 200 条且缺少分页信息，CLI 会提示升级 Worker。部署支持 `nextCursor` 的 Worker 后即可查询全部记录。
- `--status` 查询一次。状态为 `queued`（排队）、`dispatched`（已下发）或 `running`（执行中）时可稍后再查。`bytes_done` 和 `bytes_total` 对应当前 `stage`，总量为 0 时暂不计算百分比。`failed` 或 `canceled` 表示任务已结束，可查看返回的 `error`。
- `success` 后，`--url` 返回 `download_url`，`--download` 直接从文件地址下载，不携带 Worker 令牌。两个操作都不会等待中转完成。
- 默认保存到当前目录，优先采用任务文件名，缺失时取直链路径的文件名，再缺失时使用任务 ID。`--output` 指定含文件名的本地路径，父目录需已存在。下载会核对服务报告的文件大小，不覆盖同名文件。成功返回 `task_id`、`path` 和字节数 `size`。

删除前可先预览。实际删除会尝试取消进行中的任务并移除记录，保留对象存储中的文件和已下载的本地文件。仅在回读确认记录不存在后返回 `changed: true`。

```sh
gearbox tunnel --delete 2572f232-6338-43e0-87f6-7246cddc9a14 --dry-run
gearbox tunnel --delete 2572f232-6338-43e0-87f6-7246cddc9a14
```

## 用 aria2 下载

先在下载服务器上启用 aria2 的 RPC 功能（`aria2c --enable-rpc`）。配置好地址和密钥后，用 `--list` 检查连接。以下命令每次提交一个下载，由服务器在默认下载目录中后台执行。

```sh
gearbox aria2 --help
gearbox aria2 --list
gearbox aria2 --add "https://example.com/file.zip"
gearbox aria2 --add "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=example"
gearbox aria2 --torrent "./示例 文件.torrent"
```

`--add` 支持 HTTP、HTTPS、FTP 和磁力链接。包含 `&` 等字符的地址请用引号括起。`--torrent` 读取运行 Gearbox 的机器上的 `.torrent` 文件并上传内容，服务器无需访问本地路径。

提交后 CLI 用返回的 GID 回读一次任务。以下是新增和 `--status` 查询的示例结果。

```json
{
  "gid": "0123456789abcdef",
  "status": "active",
  "name": "file.zip",
  "bytes_total": 10485760,
  "bytes_done": 5242880,
  "speed": 1048576,
  "save_to": "/downloads"
}
```

### 查看任务状态

```sh
gearbox aria2 --list
gearbox aria2 --status 0123456789abcdef
```

`--list` 依次列出活动、等待（含暂停）和已停止的任务，自动翻页，空列表返回 `[]`。`index` 仅在当次查询中有效。用完整的 16 位十六进制 `gid` 查询单个任务。

- `active` 表示下载或做种中，`seeder: true` 表示本机正在做种。`waiting` 表示排队，`paused` 表示已暂停。`complete`、`error` 和 `removed` 分别表示已完成、失败和已移除。失败时可查看 `error_code`。
- `bytes_done` 和 `bytes_total` 单位为字节，`speed` 单位为字节/秒。刚提交时 `name` 可能为空，`bytes_total` 为 0 时可能尚未获取大小。
- 磁力链接获取元数据后可能生成新任务。若结果包含 `followed_by`，用其中的 GID 查询实际文件下载进度。

### 清理已完成的 aria2 记录

```sh
gearbox aria2 --clear --dry-run
gearbox aria2 --clear
```

预览在 `candidates` 中列出本次可清理的记录。**去掉 `--dry-run` 会直接执行**，仅移除执行时状态为 `complete` 的记录，保留已下载的文件和所有其他状态的任务，包括仍在做种的任务。

CLI 先读完已停止任务的所有分页，再按 GID 逐条清理并回读核对。成功时返回清理数量，例如 `{"action":"clear","changed":true,"dry_run":false,"removed":2}`。没有符合条件的记录时跳过写入。若遇到 `write_unconfirmed`，先用 `--list` 或 `--clear --dry-run` 核对，避免重复操作。

## 浏览阿里云盘

```sh
gearbox aliyunpan file --help
gearbox aliyunpan file --list
gearbox aliyunpan file --list --path "/电影"
gearbox aliyunpan file --list --path "/电影/纪录片 4K"
```

`--list` 默认列出服务端当前网盘的根目录 `/`。每次只列出一层，自动读取 `GET /api/files` 的所有分页，按服务端顺序输出 JSON 数组。空目录返回 `[]`。以下是根目录的示例结果。

```json
[
  {"index":1,"file_id":"folder-1","name":"电影","path":"/电影","is_folder":true,"size":0,"updated_at":"2026-01-02 08:00:00"},
  {"index":2,"file_id":"file-2","name":"清单.txt","path":"/清单.txt","is_folder":false,"size":1024,"updated_at":"2026-01-01 08:00:00"}
]
```

`index` 由 CLI 在本地生成，文件和目录一起从 1 连续编号，跨页累加，每次查询重新开始。通过 Skill 浏览时，可以说「进入第 1 项」。在上例中，Skill 会用第 1 项的路径 `/电影` 查询下一级。序号仅对当次列表有效。

查看下一级时，选取 `is_folder` 为 `true` 的条目，将完整的 `path` 原样传给 `--path`。在终端中用引号括起包含空格的路径。文件的 `size` 单位为字节，`updated_at` 使用服务端返回的时间。传入文件路径会返回 `invalid_argument`。任一页请求失败时，命令会报错退出，不输出部分结果。

## 重命名云盘文件和目录

使用 Skill 时，可以说「重命名第 2 项」或「把第 2 项改名为 旅行记录.mp4」。未指定新名称时，Skill 将开头至多两个连续汉字的小写无声调全拼加在原名前面，例如 `流浪地球.mp4` → `liulang流浪地球.mp4`。首字符为英文、数字或符号等非汉字时，加一个随机小写字母，例如 `2026.zip` → `k2026.zip`。Skill 先展示新旧名称，确认后按展示的名称执行。

CLI 要求显式传入原路径和新名称。一次重命名一个文件或子目录，保留所在目录。先用 `--dry-run` 预览，核对后去掉该参数直接提交。

```sh
gearbox aliyunpan file --rename "/电影/流浪地球.mp4" --new-name "liulang流浪地球.mp4" --dry-run
gearbox aliyunpan file --rename "/电影/流浪地球.mp4" --new-name "liulang流浪地球.mp4"
```

`--new-name` 是包含所需扩展名的完整新名称，不能包含目录分隔符。新名称以 `-` 开头时使用 `--new-name=-示例.mp4`。与 WebUI 一致，新名称首尾空白会被去掉。禁止重命名根目录。同目录下已有目标名称时返回 `conflict`，不会覆盖。

预览或名称未变时跳过写入，返回 `changed: false`。提交时调用 `POST /api/files/rename`，回读父目录核对文件 ID 和新路径。以下是成功改名的示例。

```json
{
  "action": "rename",
  "dry_run": false,
  "changed": true,
  "file_id": "file-1",
  "is_folder": false,
  "old_name": "流浪地球.mp4",
  "new_name": "liulang流浪地球.mp4",
  "old_path": "/电影/流浪地球.mp4",
  "new_path": "/电影/liulang流浪地球.mp4"
}
```

## 删除云盘文件和目录

与 WebUI 的「删除」一致，选中的文件或整个目录会移入**云盘回收站**。服务器已下载的副本会保留。每项传一个 `--delete`，先用 `--dry-run` 查看完整路径、文件 ID 和类型。

```sh
gearbox aliyunpan file --delete "/电影/示例.mp4" --dry-run
gearbox aliyunpan file --delete "/电影/示例.mp4" --delete "/电影/旧目录" --dry-run
```

**去掉 `--dry-run` 会直接执行，CLI 不再询问。** 使用 Skill 时，可以说「删除第 2、4 项」。Skill 会根据已展示的列表定位条目，预览并列出完整路径和数量，等你确认后再执行。

只接受具体的云盘绝对路径，按原名匹配，不展开通配符。禁止选择根目录、重复路径，或同时选择目录和它的子项。执行前会重新查询父目录，任一目标不存在时整批不提交。预览不会锁定文件，确认期间请避免切换网盘或替换同名文件。

CLI 调用 `POST /api/files/delete`，随后回读父目录，核对服务端返回的成功项。以下是上面两项都删除成功时的结果。

```json
{
  "action": "delete",
  "dry_run": false,
  "changed": true,
  "removed": 2,
  "items": [
    {"path":"/电影/示例.mp4","file_id":"file-1","is_folder":false,"state":"trashed"},
    {"path":"/电影/旧目录","file_id":"folder-2","is_folder":true,"state":"trashed"}
  ]
}
```

`removed` 按选中项计数，目录只算一项。预览时 `changed` 为 `false`，`removed` 为 0，状态为 `pending`。批量删除可能部分成功，遇到失败或无法确认的条目时命令退出码为 1。查看标准错误中的 `items`，按 `trashed`（已移入回收站）、`failed`（失败）和 `unconfirmed`（待核对）区分结果，避免整批重试。

## 下载到阿里云盘 WebUI 服务器

```sh
gearbox aliyunpan file --download "/电影/示例.mp4"
gearbox aliyunpan file --download "/电影/纪录片 4K"
```

每次传入一个文件或子目录的云盘绝对路径。目录会连同其中的内容一起下载。服务器固定保存到 `/data/a1550caff46f42c2847572695905039b`，保留云盘目录结构，无需指定保存位置。第一个示例的文件会保存为 `/data/a1550caff46f42c2847572695905039b/电影/示例.mp4`。CLI 不请求覆盖已有文件。

使用 Skill 时，可以在列出文件后说「下载第 2 项」。Skill 使用已展示列表中 `index` 为 `2` 的条目的完整 `path` 提交任务。

CLI 调用 `POST /api/transfer/download`，随后按任务 ID 回读一次状态。服务器在后台继续下载。示例返回值如下。

```json
{
  "job_id": "0123456789abcdef",
  "state": "running",
  "path": "/电影/示例.mp4",
  "save_to": "/data/a1550caff46f42c2847572695905039b"
}
```

`queued`、`running`、`paused` 分别表示排队中、下载中和已暂停，`completed` 表示已完成。用 `gearbox aliyunpan task --list` 按 `job_id` 核对后续进度。遇到 `write_unconfirmed` 时先核对已有任务，避免重复提交。

服务器进程需要能写入固定目录，且该目录应在 WebUI 允许访问的范围内。若返回 `permission_denied`，检查服务端的目录白名单。需要显式配置时，可在启动 WebUI 时加入 `--local-root /data/a1550caff46f42c2847572695905039b`，同时保留其他需要开放的根目录。

## 查看下载任务与清理传输记录

```sh
gearbox aliyunpan task --list
gearbox aliyunpan task --clear --dry-run
gearbox aliyunpan task --clear
```

`--list` 只返回下载任务，最新的排在前面。没有下载任务时返回 `[]`。`index` 是本次列表的序号，跟踪同一任务时使用 `job_id`。`speed` 单位为字节/秒，`created_at` 为 Unix 毫秒时间戳。

```json
[
  {
    "index": 1,
    "job_id": "0123456789abcdef",
    "title": "示例.mp4",
    "state": "running",
    "save_to": "/data/a1550caff46f42c2847572695905039b",
    "files_total": 1,
    "files_done": 0,
    "files_failed": 0,
    "bytes_total": 4194304,
    "bytes_done": 1048576,
    "speed": 524288,
    "created_at": 1767312000000
  }
]
```

**`--clear` 与 WebUI 的「清理已结束」范围一致，会清理上传和下载两类记录。** 包括已完成（`completed`）、失败（`failed`）和已取消（`canceled`）的任务。排队中、运行中和已暂停的任务会保留，云盘文件和服务器上的文件均不受影响。

`--clear --dry-run` 在 `candidates` 中列出待清理记录的 ID、类型、名称和状态，不执行清理。实际执行 `--clear` 时按服务端当时的状态批量清理并回读核对，`removed` 为服务器实际移除的条数。没有已结束记录时跳过写请求，返回 `changed: false` 和 `removed: 0`。

```json
{"action":"clear","changed":true,"dry_run":false,"removed":3}
```

## 查询 Driller

```sh
gearbox driller group --help
gearbox driller rule --help
gearbox driller rule --search aaa
```

## 管理代理分组

列表包含已禁用的分组，按服务端返回的分组排序号和 ID 排列。`--search` 在本地按名称做不区分大小写的子串匹配，未命中时返回 `[]`。以下写操作均为独立预览，执行前核对目标 ID，去掉 `--dry-run` 即可提交。

```sh
gearbox driller group --list
gearbox driller group --search 香港
gearbox driller group --add '{"name":"香港","type":"select","filter_rule":"香港|HK"}' --dry-run
gearbox driller group --update '{"id":7,"sort_num":3,"default_rule_sort_num":50}' --dry-run
gearbox driller group --update '{"id":7,"type":"url-test","config":{"url":"https://example.com/","interval":300}}' --dry-run
gearbox driller group --disable 7 --dry-run
gearbox driller group --enable 7 --dry-run
gearbox driller group --delete 7 --dry-run
```

新增需要 `name` 和 `type`，默认启用。修改需要正整数 `id` 和至少一个变更字段，未指定的字段保留原值。重复新增相同分组会返回 `changed: false`，同名且配置不一致时返回 `conflict`。

| 字段 | 含义 |
|---|---|
| `name` | 分组名称。分流规则通过 `strategy` 引用这个名称 |
| `type` | `select`、`url-test`、`fallback` 或 `load-balance` |
| `config` | 可选 JSON 对象，也可以是包含对象的 JSON 字符串。写入时整体替换，查询时为服务端存储的文本，传 `""` 清空 |
| `filter_rule` | 可选，匹配节点名称的 JavaScript 正则表达式。传 `""` 清空。当前服务端未匹配到任何节点时会返回全部节点 |
| `sort_num` | 分组自身的排序号，可选整数，允许 `0`，传 `null` 清空 |
| `default_rule_sort_num` | 规则采用该组策略且未指定排序号时使用的值。可选整数，允许 `0`，传 `null` 恢复服务端默认值 |

**改名、禁用或删除分组不会自动修改引用它的规则。** 调整分组的规则默认排序号只影响之后保存且未指定排序号的规则，不会重排已有规则。

## 查询分流规则

命令通过 `Authorization: Bearer` 请求头发送令牌，向 `POST /api/listRule` 提交 `{"matching_condition":"aaa"}`。查询方式与 Driller 管理页一致，按匹配条件模糊搜索，包含已启用和已停用的规则。关键词中的 `%` 和 `_` 遵循服务端 SQL `LIKE` 通配符语义。

成功时，标准输出为 JSON 数组，保留服务端字段和顺序。无匹配项时输出 `[]`。以下为示例结果。

```json
[
  {
    "id": 1,
    "rule_type": "DOMAIN-SUFFIX",
    "matching_condition": "aaa.example",
    "strategy": "DIRECT",
    "param": null,
    "sort_num": 20,
    "status": 1
  }
]
```

## 管理分流规则

一次调用只执行一个操作，不弹出确认提示。下列示例均使用 `--dry-run` 预览。执行时去掉 `--dry-run`，将示例 ID 换成搜索结果中核对过的 `id`。

```sh
gearbox driller rule --add '{"rule_type":"DOMAIN-SUFFIX","matching_condition":"example.com","strategy":"DIRECT"}' --dry-run
gearbox driller rule --add '{"rule_type":"DOMAIN","matching_condition":"api.example.com","strategy":"DIRECT","sort_num":20}' --dry-run
gearbox driller rule --update '{"id":42,"strategy":"REJECT"}' --dry-run
gearbox driller rule --update '{"id":42,"sort_num":0}' --dry-run
gearbox driller rule --disable 42 --dry-run
gearbox driller rule --enable 42 --dry-run
gearbox driller rule --delete 42 --dry-run
```

| 字段 | 新增 | 修改 |
|---|---|---|
| `id` | 由服务端分配 | 必填，正整数 |
| `rule_type` | 必填 | 可选 |
| `matching_condition` | 必填，匹配条件 | 可选 |
| `strategy` | 必填，使用 `DIRECT`、`REJECT` 或实际代理组名 | 可选 |
| `param` | 默认空字符串 | 传 `""` 清空 |
| `sort_num` | 可选整数，允许 0 | 可单独修改，省略时由服务端在保存时设置 |

规则类型与管理页一致，支持 `DOMAIN-SUFFIX`、`DOMAIN-KEYWORD`、`DOMAIN`、`IP-CIDR`、`PROCESS-NAME`、`PROCESS-PATH`。CLI 不校验代理组是否存在。

新增默认启用。修改时除 ID 外至少提供一个字段，除排序号外，省略的字段保持不变。状态单独用 `--enable` 或 `--disable` 设置，`1` 表示启用，`0` 表示禁用。删除、启用、禁用只接受一个 ID。

CLI 不设置默认排序号。指定 `sort_num` 时按原值提交，省略时由服务端按策略设置。修改其他字段时若要保留手动排序号，请一并传入原值。保存后的 `after.sort_num` 显示服务端返回的实际值。

CLI 核验的是 Driller 保存的规则。当前 `cf-worker-driller/server/config.js` 中的 `_getRules` 仅在 `param` 为空时拼接附加参数，因此非空参数可以保存，但生成的 Clash YAML 可能缺少该参数。

## Agent 调用约定

- 浏览云盘时先用 `gearbox aliyunpan file --list` 查看根目录，或用 `--path` 指定已知目录。将返回的目录路径作为单个参数传入，保留首尾空格。
- 重命名时由 Skill 确定候选名称，先用 `--dry-run` 预览。用户确认后复用同一名称，按 `file_id` 核对目标。
- 删除前运行 `gearbox aliyunpan file --delete <云盘绝对路径> --dry-run`，核对 `path` 和 `file_id`，向用户确认待移入回收站的条目。
- 查阿里云盘下载进度时运行 `gearbox aliyunpan task --list`。仅在用户要求清理已结束的上传和下载记录时运行 `gearbox aliyunpan task --clear`。预览时加 `--dry-run`。
- 用 `gearbox aria2 --add` 提交链接，用 `--torrent` 上传种子。查询进度用 `--list` 或 `--status <GID>`。清理 aria2 已完成记录用 `gearbox aria2 --clear`，预览时加 `--dry-run`。
- 文件中转用 `gearbox tunnel --add` 提交链接，或用 `gearbox tunnel --list` 查询全部任务，保留 `task_id` 用于后续操作。成功后按需用 `--url` 获取直链或 `--download` 保存到本地。删除中转记录前可用 `--delete <任务 ID> --dry-run` 核对状态。
- `gearbox driller group --help` 和 `gearbox driller rule --help` 输出 JSON。调用进程时可以把整个 JSON 对象序列化为一个参数，或给 `--add`、`--update` 传 `-` 并通过标准输入写入 JSON。避免将用户输入拼接成 shell 命令。
- 先用 `--search` 获取候选项，核对分组名称或规则匹配条件和 ID。搜索可能返回多条结果，不应直接选第一条。
- Driller 写操作均可加 `--dry-run`。预览会读取当前配置和远程记录，不调用写接口。预览不会锁定记录，实际执行时会重新读取。

```sh
printf '%s' '{"id":42,"strategy":"DIRECT"}' | gearbox driller rule --update - --dry-run
```

成功时退出码为 `0`，标准输出是一个 JSON 值。列表查询返回数组，云盘重命名返回新旧路径，删除返回逐项结果，下载和单项状态查询返回任务信息，清理返回移除数量，Driller 写操作返回变更前后的记录。下例展示新增规则的返回值。

```json
{
  "action": "add",
  "dry_run": false,
  "changed": true,
  "before": null,
  "after": {
    "id": 42,
    "rule_type": "DOMAIN-SUFFIX",
    "matching_condition": "example.com",
    "strategy": "DIRECT",
    "param": "",
    "sort_num": 1,
    "status": 1
  }
}
```

- 新增成功后可直接读取 `after.id`。预览新增时尚未分配 ID。删除时 `after` 为 `null`。
- `changed` 仅在实际写入且回读核验通过时为 `true`。预览时为 `false`，可比较 `before` 和 `after`。重复提交相同规则或已生效的状态不会再次写入。
- Driller 的写接口只返回 `{}`，CLI 通过再次查询核验结果。查询与写入之间没有事务保护，应避免并发修改同一分组或规则。

失败时退出码为 `1`，标准错误输出一个 JSON 对象，例如 `{"code":"not_found","error":"未找到 ID 为 42 的规则"}`。Agent 可按 `code` 分支处理。

| 错误码 | 建议处理 |
|---|---|
| `invalid_argument` | 检查操作、字段和数据类型 |
| `install_error` | 检查正式 Skill 目录，重新执行安装脚本以登记路径 |
| `update_error` | 根据具体原因检查下载、版本校验和文件占用情况，回滚失败时保留错误中给出的备份 |
| `config_error`、`auth_failed` | 检查本地配置或令牌 |
| `not_logged_in` | 在 WebUI 中登录阿里云盘账号 |
| `permission_denied` | 检查 WebUI 允许访问的目录是否包含固定下载目录 |
| `task_not_ready` | 文件尚未中转完成，稍后用 `gearbox tunnel --status <任务 ID>` 查询 |
| `download_failed` | 用对应服务的 `--status` 或阿里云盘 WebUI 核对任务。下载到本地失败时检查网络、目录权限和可用空间 |
| `delete_failed` | 按 `items` 逐项核对云盘删除结果，保留已成功项的记录 |
| `not_found` | 核对中转任务 ID、aria2 任务 GID、云盘路径和服务地址，或重新查询 Driller 目标并确认 ID |
| `conflict` | 下载到本地或云盘重命名时选择未占用的新名称。Driller 存在同名分组或同类型和匹配条件的规则时，核对后按 ID 操作 |
| `write_unconfirmed` | 写入可能已生效，先查询核对，避免直接重试 |
| `api_error`、`request_failed`、`invalid_response` | 检查服务地址、网络和接口响应 |
| `internal_error` | 检查 CLI 运行环境和输出通道 |

## 开发

```sh
go build -o gearbox .
go test ./...
go vet ./...
```

测试使用临时配置和本地 HTTP 服务，无需线上令牌。

## 发布版本

将 [发布工作流](.github/workflows/release.yml) 推送到默认分支 `main` 后，在 GitHub 上手动发布。

1. 打开 [Actions → Release](https://github.com/tianyl1984/gearbox/actions/workflows/release.yml)，点击 **Run workflow**。
2. 选择要发布的分支，填写三段式版本号，例如 `1.2.3` 或 `v1.2.3`。两种输入都会生成标签 `v1.2.3`。
3. 点击 **Run workflow**。工作流会为所选提交创建本地标签，检出该标签并运行测试。构建和打包成功后，工作流会推送标签并创建 [GitHub Release](https://github.com/tianyl1984/gearbox/releases)。

工作流将同一 Tag 写入 CLI 的 `main.version` 和打包副本中 `SKILL.md` 的 `metadata.version`。仓库中保留 `__VERSION__` 占位符。每个 CLI 压缩包的根目录只有一个可执行文件。附件名使用 Go 的 `gearbox-<GOOS>-<GOARCH>.zip` 格式，不含版本号。

| 平台或用途 | 发布附件 | 内容 |
|---|---|---|
| Windows x64 | `gearbox-windows-amd64.zip` | `gearbox.exe` |
| Windows ARM64 | `gearbox-windows-arm64.zip` | `gearbox.exe` |
| macOS Intel | `gearbox-darwin-amd64.zip` | `gearbox` |
| macOS Apple 芯片 | `gearbox-darwin-arm64.zip` | `gearbox` |
| Skill（通用） | `gearbox-skill.zip` | `gearbox/SKILL.md`、业务文档 `references/` 和安装脚本 `scripts/` |
| 更新 | `gearbox-version.json` | `version` 为发布 Tag，`checksums` 按五个 ZIP 的文件名记录各自的 SHA-256 十六进制值 |

脚本可以按附件名[下载最新版](https://docs.github.com/en/repositories/releasing-projects-on-github/linking-to-releases)。在 Apple 芯片 Mac 上可用以下命令下载 CLI。

```sh
curl -fL -O https://github.com/tianyl1984/gearbox/releases/latest/download/gearbox-darwin-arm64.zip
```

要固定版本，将路径中的 `releases/latest/download/` 换成 `releases/download/v1.2.3/`。

工作流使用 GitHub 自动提供的 `GITHUB_TOKEN`，需要仓库允许 `contents: write` 和创建版本标签。无需配置个人令牌或业务凭据。普通推送不会触发发布。

已有 Release 或同名标签指向其他提交时，工作流会停止。如果标签已推送但尚未创建 Release，可在原提交上重跑该版本。
