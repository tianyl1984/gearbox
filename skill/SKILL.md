---
name: gearbox
description: 在 macOS 或 Windows 上安装、更新 Gearbox CLI，或用它管理 Driller 分流规则，包括查询、设置直连或阻断、指定代理组、调整排序、启停和删除。
---

## 安装 Gearbox CLI

在包含本文件的 Skill 目录中操作。先运行 `gearbox --help`。已有可用版本且用户未要求更新时直接使用。需要安装或更新时，读取并执行当前系统对应的脚本。脚本自动选择 x64 或 ARM64，下载 GitHub 最新 Release 中的 CLI，仅安装到当前用户目录。

| 系统 | 安装命令 | 安装后验证 |
|---|---|---|
| macOS | `/bin/bash ./scripts/install.sh` | `"$HOME/.local/bin/gearbox" --help` |
| Windows PowerShell 5.1 或更高版本 | `& .\scripts\install.ps1` | `& "$env:LOCALAPPDATA\Programs\Gearbox\gearbox.exe" --help` |

确认命令退出码为 0，且输出包含 `usage` 的 JSON。脚本会按需更新 macOS 的 zsh 或 bash 启动文件，或 Windows 的用户级 PATH。若当前会话仍找不到命令，或命中了旧版本，后续用上表的完整路径执行。向用户报告安装位置和验证结果。

安装无需 Driller 令牌。不要用查询或写入规则来验证安装。若下载或脚本执行失败，报告具体原因，保留现有配置。

## 业务文档

- [Driller 代理服务与分流规则](references/driller.md)
