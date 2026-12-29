# Driller 代理分组与分流规则

用 `gearbox driller group` 管理代理分组，用 `gearbox driller rule` 管理分流规则。每次调用执行一个操作。需要核对参数时，在模块后加 `--help` 读取 JSON 帮助。CLI 自行读取 `~/.config/gearbox/config.json`，无需读取、打印或传递令牌。

## 代理分组

用 `--list` 查看所有分组，`--search` 按名称包含的关键词搜索，忽略大小写。结果包含禁用的分组。核对完整名称、状态和 ID，多个候选时不要直接选第一条。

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

- 新增需要 `name` 和 `type`，默认启用。类型可选 `select`、`url-test`、`fallback`、`load-balance`。修改只传 `id` 和需要调整的字段。
- `config` 接受 JSON 对象或其字符串形式，会替换整份配置。只改其中一项时，先解析现有文本并保留其他键。`filter_rule` 是匹配节点名称的 JavaScript 正则表达式，没有匹配时服务端会返回所有节点。两个字段均可传 `""` 清空。
- `sort_num` 调整分组本身的顺序。`default_rule_sort_num` 影响之后保存且未指定排序号的规则，不重排已有规则。两个排序号都允许 `0`。传 `null` 分别表示清空分组排序号、恢复服务端规则默认排序号。
- 规则通过 `strategy` 引用分组名称。改名、禁用或删除分组可能使引用失效，向用户说明影响。不要自行修改关联规则。

## 分流规则

### 确定目标

用户只要求查询时，返回匹配结果即可。用户按域名、关键词或进程描述要修改的规则时，先搜索。

```sh
gearbox driller rule --search example.com
```

搜索按 `matching_condition` 模糊匹配，`%` 和 `_` 是通配符。结果为规则数组，包含启用和禁用的规则，空数组表示没有匹配项。搜索结果不能直接证明某次请求实际命中了哪条规则。

- 核对 `rule_type`、完整的 `matching_condition`、`strategy`、`status` 和 `id`。例如搜索 `example.com` 也可能返回 `notexample.com`。
- 用户已给出明确 ID 时，可直接按 ID 操作。若仍有多个可能的目标，列出候选 ID 和区别，请用户指明，避免直接选第一条。
- 用户要求“让 example.com 及其子域名直连”时，查找条件为 `example.com` 的 `DOMAIN-SUFFIX` 规则。不存在时新增，已有时按 ID 修改策略。若该规则已禁用，还需要启用才能生效。若用户只要求编辑规则，保留原启用状态。
- “阻断”使用 `REJECT`，“禁用规则”使用 `--disable`。禁用后流量仍可能命中其他规则。

### 构造命令

下列写操作是独立的预览示例。将 `42` 替换为目标 ID。用户只要求预览时保留 `--dry-run`。目标和写入意图明确后，去掉该参数即可提交。CLI 不会再次提示确认。

```sh
gearbox driller rule --add '{"rule_type":"DOMAIN-SUFFIX","matching_condition":"example.com","strategy":"DIRECT"}' --dry-run
gearbox driller rule --update '{"id":42,"strategy":"REJECT"}' --dry-run
gearbox driller rule --update '{"id":42,"sort_num":0}' --dry-run
gearbox driller rule --enable 42 --dry-run
gearbox driller rule --disable 42 --dry-run
gearbox driller rule --delete 42 --dry-run
```

新增需提供 `rule_type`、`matching_condition` 和 `strategy`，默认启用。修改只传正整数 `id` 和需要调整的字段。启停和删除只传一个 ID。不要把整条搜索结果直接传给 `--update`。

| 字段 | 取值与处理 |
|---|---|
| `rule_type` | 精确域名用 `DOMAIN`，域名及其子域名用 `DOMAIN-SUFFIX`，域名关键词用 `DOMAIN-KEYWORD`。其他类型为 `IP-CIDR`、`PROCESS-NAME`、`PROCESS-PATH`。 |
| `matching_condition` | 使用与类型对应的域名、关键词、网段、进程名或路径。域名条件不含协议、端口或 URL 路径。 |
| `strategy` | 直连用 `DIRECT`，阻断用 `REJECT`。走代理时用 `gearbox driller group --search <关键词>` 核对启用的分组，填写完整名称。 |
| `param` | 可选字符串。修改时省略会保留原值，传 `""` 清空。 |
| `sort_num` | 可选整数，保留显式的 `0`。未指定就省略，服务端在保存时按策略设置。若用户要求保留原排序号，先查出原值并一并提交。 |

## 两个模块的调用约定

写操作示例均带 `--dry-run`。需要实际执行时去掉该参数。使用参数数组传递动态值。将 JSON 序列化为单个参数，或用 `--add -`、`--update -` 从标准输入读取一个 JSON 对象，避免把用户输入拼接进 shell 命令。

退出码为 `0` 时解析标准输出。写操作先看 `dry_run`，预览只展示计划，不代表已执行。实际提交后，`changed: true` 表示 CLI 已回读核验，`changed: false` 表示无需重复写入。根据 `before` 和 `after` 报告实际变化。新增 ID 取 `after.id`，删除后 `after` 为 `null`，状态 `1` 表示启用、`0` 表示禁用。

退出码为 `1` 时读取标准错误中的 `code` 和 `error`。

- `not_found` 或 `conflict` 时重新查询并核对目标，避免自动改动其他分组或规则。
- `write_unconfirmed` 时写入可能已生效。先查询核对，无法确认就报告不确定性，避免直接重试。
- `invalid_argument` 时根据 `--help` 检查参数。遇到 `config_error` 或 `auth_failed` 时提示用户检查本地配置。其他错误按实际原因报告。
