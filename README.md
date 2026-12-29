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

从 Skill 目录之外执行 `gearbox update`。命令会下载最新 Release 的 [gearbox-version.json](https://github.com/tianyl1984/gearbox/releases/latest/download/gearbox-version.json)，无需 GitHub 令牌或 REST API。若 CLI 或 Skill 版本不同，命令会按文件中的同一个 Tag 下载当前平台的 CLI 和通用 Skill，分别核对 SHA-256，再替换当前执行的 CLI 和整个已登记的 Skill 目录。请将个人文件保存在该目录之外。更新不会读写 Driller 的 `config.json`。

```json
{
  "changed": true,
  "before": {"cli": "v1.2.2", "skill": "v1.2.2"},
  "after": {"cli": "v1.2.3", "skill": "v1.2.3"}
}
```

若两个组件均为最新版，返回 `changed: false` 并跳过两个 ZIP 的下载。版本文件缺失、下载失败或校验失败时保留原安装，替换或回读失败时会尝试回滚。也可以直接告诉 Agent「请执行 gearbox update 更新 Gearbox，重新读取 SKILL.md 并报告两个组件的版本变化」。

## 配置 Driller

```sh
gearbox driller group --help
gearbox driller rule --help
gearbox driller rule --search aaa
```

首次查询会创建 `~/.config/gearbox/config.json`，权限为 `0600`。将两个占位值替换为 Worker 的访问地址和 API 令牌，然后重新执行查询。地址无需包含 `/api/listRule`，令牌无需包含 `Bearer` 前缀。

```json
{
  "driller": {
    "host": "https://xxx",
    "token": "xxx"
  }
}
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

- `gearbox driller group --help` 和 `gearbox driller rule --help` 输出 JSON。调用进程时可以把整个 JSON 对象序列化为一个参数，或给 `--add`、`--update` 传 `-` 并通过标准输入写入 JSON。避免将用户输入拼接成 shell 命令。
- 先用 `--search` 获取候选项，核对分组名称或规则匹配条件和 ID。搜索可能返回多条结果，不应直接选第一条。
- 所有写操作均可加 `--dry-run`。预览会读取当前配置和远程记录，不调用写接口。预览不会锁定记录，实际执行时会重新读取。

```sh
printf '%s' '{"id":42,"strategy":"DIRECT"}' | gearbox driller rule --update - --dry-run
```

成功时退出码为 `0`，标准输出是一个 JSON 值。查询返回数组。写操作返回变更前后的记录。下例展示新增规则的返回值。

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
| `not_found` | 重新查询目标，确认 ID |
| `conflict` | 存在同名分组，或同类型和匹配条件的规则，核对后按 ID 操作 |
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

工作流使用 GitHub 自动提供的 `GITHUB_TOKEN`，需要仓库允许 `contents: write` 和创建版本标签。无需配置个人令牌或 Driller 凭据。普通推送不会触发发布。

已有 Release 或同名标签指向其他提交时，工作流会停止。如果标签已推送但尚未创建 Release，可在原提交上重跑该版本。
