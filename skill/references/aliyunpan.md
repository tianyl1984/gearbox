# 阿里云盘浏览、下载与任务管理

用 `gearbox aliyunpan file --list` 查看服务端当前网盘的根目录。已知目录路径时可以直接用 `--path` 查询。每次只列出该目录的直接子项，CLI 会自动翻页。

```sh
gearbox aliyunpan file --help
gearbox aliyunpan file --list
gearbox aliyunpan file --list --path "/电影"
gearbox aliyunpan file --list --path "/电影/纪录片 4K"
```

`--list` 成功时，标准输出是 JSON 数组。`[]` 表示空目录。每项包含 `index`、`file_id`、`name`、`path`、`is_folder`、`size`（字节）和 `updated_at`。

## 按序号选择条目

展示列表时，把 CLI 返回的 `index` 显示在名称前，并标明文件或目录。文件和目录一起从 1 连续编号，跨页累加。筛选或分批展示时保留原序号。每次查询都会重新编号。

用户说「进入第 2 项」时，在用户所指的已展示列表中查找 `index` 为 `2` 的条目。默认使用最近展示的列表。若该项是目录且 `path` 为 `/电影`，执行 `gearbox aliyunpan file --list --path "/电影"`。若该项是文件，说明它无法进入。

序号只用于在对话中定位条目。后续操作使用该条目的 `path` 或 `file_id`，不要把序号传给服务端。若列表上下文缺失、序号不存在或指代不清，先请用户明确目标，避免把旧序号套到重新查询的列表上。

用户要看下一级时，在当前列表中找到 `is_folder` 为 `true` 的目标目录，将它的完整 `path` 原样作为 `--path` 的单个参数传入。保留路径中的空格和特殊字符，避免将路径拼入 shell 命令。只查询用户需要的目录。

## 下载到服务器

用户明确要求下载时，每次用 `--download` 传一个文件或子目录的完整云盘路径。用户说「下载第 2 项」时，取已展示列表中 `index` 为 `2` 的条目的 `path`。按名称指定但无法唯一定位时，先列出候选项。将路径作为单个参数原样传入。

```sh
gearbox aliyunpan file --download "/电影/示例.mp4"
gearbox aliyunpan file --download "/电影/纪录片 4K"
```

下载由 WebUI 服务器在后台执行，固定保存到 `/data/a1550caff46f42c2847572695905039b`。无需询问保存位置，也不传 `--path` 或本地目录。下载目录时包含全部子项，保留云盘路径层级，不请求覆盖已有文件。

CLI 提交并回读任务后，向用户报告云盘路径 `path`、服务器目录 `save_to`、任务 ID `job_id` 和当前状态 `state`。`queued` 表示排队中，`running` 表示正在下载，`paused` 表示已暂停。只有 `completed` 才报告已完成。

## 查看下载任务

运行 `gearbox aliyunpan task --list` 查询进度，避免重新提交下载。结果仅包含下载任务，最新在前，空数组表示没有下载记录。展示时保留任务序号 `index`，注明名称 `title`、状态 `state`、文件数和进度。跨次查询用 `job_id` 匹配，任务序号和文件序号各自独立。

- `files_done`、`files_total`、`files_failed` 分别为完成数、总数和失败数。
- `bytes_total` 大于 0 时，用 `bytes_done / bytes_total` 计算进度。总量为 0 时按状态报告。`speed` 单位为字节/秒。
- `save_to` 是服务器保存目录，`created_at` 是创建时间的 Unix 毫秒时间戳。

## 清理已结束的任务

清理范围与 WebUI 一致，**包含上传和下载**中已完成（`completed`）、失败（`failed`）及已取消（`canceled`）的记录。保留排队中、运行中、已暂停的任务和所有文件。

- 用户只想预览时，运行 `gearbox aliyunpan task --clear --dry-run`，按 `candidates` 中的 `type` 区分上传和下载，报告候选记录。`task --list` 不含上传记录，不能用它代替预览。
- 用户要求清理已结束任务时，运行 `gearbox aliyunpan task --clear`，按 `removed` 报告实际清理数量。预览后可能有其他任务结束，实际清理范围以执行时为准。
- 若用户限定只清理下载、单条任务或某一状态，不要执行全量清理，说明当前命令的范围。

## 配置与错误处理

CLI 自行读取 `~/.config/gearbox/config.json`。`aliyunpan` 与 `driller` 同级，`host` 填 WebUI 服务地址（例如 `http://127.0.0.1:8080`），`token` 填服务端 `ALIYUNPAN_WEBUI_API_TOKEN` 的值，省略 `Bearer` 前缀。无需读取、打印或让用户在对话中提供令牌。

退出码为 `1` 时读取标准错误中的 `code` 和 `error`。查询失败时不要将结果报告为空目录。

- `config_error` 或 `auth_failed` 时提示用户核对本地 `aliyunpan.host`、`aliyunpan.token` 和服务端 API 令牌设置。
- `not_logged_in` 时提示用户在 WebUI 中登录阿里云盘账号。
- `permission_denied` 时提示用户检查 WebUI 允许访问的目录是否包含固定下载目录，禁止改用其他目录重试。
- `write_unconfirmed` 时先核对执行结果，避免直接重试。下载用 `task --list` 核对，清理用 `task --clear --dry-run` 核对剩余记录。`download_failed` 时报告任务 ID 和失败或取消状态。
- `invalid_argument` 或 `not_found` 时，核对参数、服务地址和目录路径。必要时列出父目录，确认目标是目录。
- 其他错误按实际原因报告。
