---
name: gearbox
description: 在 macOS 或 Windows 上安装 Gearbox、查看版本、同时更新 CLI 和 Skill。通过 tunnel 中转下载文件、查询任务状态、获取直链、保存到本地或删除任务。用 aria2 下载链接、磁力链接或本地种子，查询任务进度、清理已完成记录。浏览阿里云盘（aliyunpan），按序号或路径重命名、删除文件和文件夹或下载到服务器，提供改名建议，查看下载进度，清理已结束的传输任务。管理 Driller 代理分组和分流规则，包括查询、配置节点过滤、设置直连或阻断、指定代理组、调整排序、启停和删除。
metadata:
  version: "__VERSION__"
---

## 安装 Gearbox

先将发布包中的 `gearbox` 文件夹完整放入当前 Agent 的用户级 Skills 目录。用正式目录的绝对路径注册 Skill，禁止传入临时解压目录或仓库源码目录。已有可用 CLI 时，日常业务直接使用，不检查更新。

首次安装、旧版迁移或修复安装记录时，进入正式的 `gearbox` 目录，读取并执行对应脚本。脚本从本文件的 `metadata.version` 获取发布标签，安装同版 CLI，记录 Skill 路径到 `~/.config/gearbox/install.json` 并按需配置用户 PATH。

| 系统 | 安装命令 | 验证命令 |
|---|---|---|
| macOS | `/bin/bash ./scripts/install.sh --skill-dir "$(pwd -P)"` | `"$HOME/.local/bin/gearbox" --version` |
| Windows PowerShell 5.1 或更高版本 | `& .\scripts\install.ps1 -SkillDir (Get-Location).Path` | `& "$env:LOCALAPPDATA\Programs\Gearbox\gearbox.exe" --version` |

确认退出码为 0，JSON 中的 `cli` 和 `skill` 均与本文件的版本相同。若当前会话找不到命令或命中了旧版本，使用上表的完整路径。报告安装位置和两个版本。

## 查看版本与更新

- 用户查询本地版本时运行 `gearbox --version`。`unknown` 表示未能识别已安装的 Skill 版本。
- 仅在用户明确要求更新时，从 Skill 目录之外运行 `gearbox update`。此命令同时替换 CLI 和整个已登记的 Skill 目录。根据 `changed`、`before` 和 `after` 报告结果。更新成功后重新读取正式目录中的 `SKILL.md`。
- 若返回 `install_error`，核对正式目录并按上面的安装步骤修复。旧版本缺少更新命令或安装脚本不支持目录参数时，先从 [最新发布包](https://github.com/tianyl1984/gearbox/releases/latest/download/gearbox-skill.zip) 安装新版 Skill。其他失败请报告具体错误，避免盲目重试。

安装、查看版本和更新都无需业务令牌。只用 `gearbox --version` 验证安装。

## 业务文档

- [文件中转下载](references/tunnel.md)（提交 HTTP(S) 地址、列出所有任务、按任务 ID 查询状态、获取直链、下载到本地和删除任务记录）
- [aria2 下载任务](references/aria2.md)（提交下载地址、磁力链接或本地种子，按 GID 查询进度，仅清理已完成记录）
- [阿里云盘文件与任务管理](references/aliyunpan.md)（按序号浏览、下载、重命名或删除，查看下载进度，清理已结束的传输记录。未指定新名称时由 Skill 建议。重命名和删除前先预览并向用户确认）
- [Driller 代理分组与分流规则](references/driller.md)
