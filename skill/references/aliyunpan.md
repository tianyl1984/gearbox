# 阿里云盘文件与任务管理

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

## 重命名文件和目录

用户说「重命名第 2 项」时，从已展示的文件列表取得该项的 `name`、`path`、`file_id` 和 `is_folder`。按路径或名称指定时，必要时先列出父目录，确认目标唯一。每次处理一个文件或目录。

### 确定新名称

用户已经指定新名称时直接采用，不附加前缀。未指定时，**由 Skill 根据原来的 `name` 提出一个建议**。只处理名称，保留原名的全部内容和扩展名。前缀与原名之间不加空格或分隔符。

- 以汉字开头，取开头连续的至多两个汉字，根据词义转成小写、无声调的全拼，拼在原名前面。只有首字符为汉字时只取该字的拼音。
- 首字符为英文字母、数字、符号、空格等非汉字时，随机选一个小写英文字母 `a` 到 `z`，拼在原名前面。每个建议只选一次。

| 原名称 | 建议名称示例 |
|---|---|
| `流浪地球.mp4` | `liulang流浪地球.mp4` |
| `重庆旅行` | `chongqing重庆旅行` |
| `猫1.jpg` | `mao猫1.jpg` |
| `2026.zip` | `k2026.zip` |
| `Album` | `mAlbum` |
| `【合集】` | `r【合集】` |

### 预览、确认和提交

1. 用 `--rename` 传原路径，`--new-name` 传完整新名称，先加 `--dry-run`。新名称不含目录，若以 `-` 开头，用 `--new-name=<新名称>`。CLI 必须收到新名称。
2. 将预览的 `file_id`、`old_path` 和类型与用户所指的条目核对。若不一致，停止并说明变化。向用户展示 **原名称 → 新名称** 及所在目录，以预览的 `new_name` 为准。服务端会去掉新名称首尾空白。若扩展名变化，明确指出。名称未变时无需提交。遇到 `conflict` 时说明同名冲突，换名后重新预览。
3. **等用户明确确认这次展示的新名称后才可修改。** 用户只要建议或预览时到此为止。用户另选名称时重新预览并确认。
4. 确认后用同一原路径和已确认的 `new_name` 再次预览。若文件 ID、类型或新旧路径变化，停止并说明。核对一致后去掉 `--dry-run` 执行一次，复用已确认的名称，禁止重新抽取字母。按 `changed` 和 `new_path` 报告结果。遇到 `write_unconfirmed` 时重新列出父目录，按 `file_id` 核对，不自动重试。

```sh
gearbox aliyunpan file --rename "/电影/流浪地球.mp4" --new-name "liulang流浪地球.mp4" --dry-run
```

## 删除文件和目录

用户说「删除第 2、4 项」时，从用户所指的**文件列表**取这两项的 `path` 和 `file_id`。不要使用下载任务的序号。用户按名称指定时先定位完整路径，有歧义时请用户选择。

1. 每个目标传一次 `--delete`，将完整云盘路径作为独立参数，先加 `--dry-run` 预览。只接受具体路径，不展开通配符。不能删除根目录、重复指定同一路径或同时选择目录和其中的子项。
2. 将预览 `items` 中的 `path`、`file_id` 和 `is_folder` 与原列表逐项核对。若有变化，停止并说明变化。向用户列出完整路径、类型和总数，说明将移入云盘回收站，目录包含所有子项，服务器下载副本会保留。用户只要预览时到此为止。
3. **等待用户明确确认**。确认后再次预览，核对目标与确认时一致。若条目缺失或 ID、类型发生变化，停止并说明变化。核对通过后，使用原路径去掉 `--dry-run` 执行一次。CLI 不再询问。

```sh
gearbox aliyunpan file --delete "/电影/示例.mp4" --dry-run
gearbox aliyunpan file --delete "/电影/示例.mp4" --delete "/电影/旧目录" --dry-run
```

按 `items` 逐项报告结果。`pending` 仅为预览，`trashed` 表示已移入回收站，`failed` 表示失败，`unconfirmed` 表示尚未核实。`removed` 按选中项计数，一个目录计一项。批量请求可能部分成功，遇到 `delete_failed` 或 `write_unconfirmed` 时读取标准错误中的 `items` 和 `reason`，缺少结果或状态未确认时查询原父目录并核对回收站。不要自动重试。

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
- `invalid_argument` 或 `not_found` 时，核对参数、服务地址和云盘路径。必要时列出父目录，确认目标和类型。
- 其他错误按实际原因报告。
