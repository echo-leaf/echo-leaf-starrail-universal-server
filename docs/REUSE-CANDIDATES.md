# 公开成品与可复用组件调研（2026-12-30）

## 结论

本轮检查了公开的游戏后端、游戏服务器管理面板，以及公开的星穹铁道相关服务端项目。没有发现一个可以直接导入 SUS、并据此宣称支持《崩坏：星穹铁道》5.0 客户端的通用成品。

可借鉴的是通用工程设计：进程管理、运行状态、数据库备份、管理界面、版本化配置、构建产物校验和自动化测试。星铁专有客户端协议、资源、重定向和登录实现不属于本项目的集成范围；任何第三方代码的复制或依赖都必须先完成许可证和平台验证。

## 候选项目对比

| 项目 | 公开定位 / 许可证 | 有价值的设计 | 对 SUS / Android 的适配判断 |
|---|---|---|---|
| [GameAP](https://github.com/gameap/gameap) | Go 游戏服务器管理面板；GitHub 组织页标注 MIT | Panel + Daemon + Game Server 分层；REST/WebSocket 状态流；多数据库；任务和权限管理 | 与 SUS 的 Go 技术栈最接近，值得优先参考其通用管理面板、审计、任务状态和节点心跳设计。但它是面向 Linux/Windows/macOS 主机的多节点管理系统，Docker 是其推荐快速部署方式；没有本项目所需的 Android/Termux 兼容证明。暂不整套引入。 |
| [Nakama](https://github.com/heroiclabs/nakama) | 通用开源游戏后端；Apache-2.0 | 权威游戏状态、RPC、实时多人、匹配、排行榜、聊天、数据库和后台任务 | 如果未来做原创游戏，这是成熟的后端候选；但它是完整游戏后端，不是星铁兼容层。官方仓库建议使用 CockroachDB 或 PostgreSQL 兼容数据库，常见快速启动依赖 Docker；对单台 Android 手机而言部署重量和数据库依赖偏高。先作为独立候选，不塞进 SUS 核心。 |
| [Colyseus](https://github.com/colyseus/colyseus) | Node.js 实时多人框架；MIT | 房间生命周期、匹配、状态同步、客户端预测、测试工具和监控面板 | 适合原创网页/跨平台多人游戏原型。它要求 Node.js 服务运行环境，客户端也要使用相应 SDK/协议；不能直接接管任意现成客户端。若以后 SUS 支持 Node 引擎，可作为独立引擎 profile 候选，但要先在 Termux 实机验证 Node 运行与资源占用。 |
| [March7thHoney](https://github.com/Mar7thDev/March7thHoney) | C# 星铁相关服务端；AGPL-3.0 | SQLite/MySQL、管理面板、source generator、协议 schema 生成、按版本分支、CI 发布 Linux ARM64 | 工程成熟度很高，能学习“精确版本分支 + 生成代码 + 回归测试 + 发布产物”的工程纪律。但当前公开 README 要求 .NET SDK 10，CI 列出的运行产物是 Windows x64、Linux x64、Linux ARM64；没有列出 Android/Termux 产物。Linux ARM64 不能直接等同 Android ARM64。AGPL-3.0 也需要单独许可证评估。只研究通用工程方法，不移植其游戏协议、客户端登录或资源处理。 |
| [hsr-local](https://github.com/lcxs1/hsr-local) | Python 本地单人模拟器；GPL-3.0；仓库已归档 | 文档化配置、版本 profile、测试夹具、独立冒烟测试、日志目录分离 | 可学习如何把“配置、版本元数据、测试夹具、存档、日志”分层；仓库文档针对 Windows 流程和旧版本客户端，已归档。不是 Android 成品，也不是 5.0 兼容证明。 |
| [Himeko-Nova-SR](https://github.com/OrihaWeave/Himeko-Nova-SR) | Zig 编写的旧版本服务端示例 | 分离 dispatch 与 game server、构建发布、测试数据结构 | README 标注 4.5 beta，构建要求 Zig x64；对当前 Android ARM64 手机目标不合适，只作为历史架构案例。 |

## 建议采用的方案

### 1. 不整体替换 SUS

SUS 当前是 Go 单二进制的 Android 控制面板/进程托管器，且已在用户的 Android 14 ARM64 Termux 环境做过真实启动和 demo engine 托管测试。直接换成一个大型游戏后端或多节点管理面板，会引入新的数据库、运行时和部署依赖，反而增加手机端失败点。

保留现有 Go 核心，继续完成：
- 存储空间与 ABI 预检；
- 引擎启动 readiness probe，而非只判断进程存在；
- 版本化 profile、文件 SHA-256 校验和安全 staged update/rollback；
- 运行日志、健康状态、错误诊断与导入导出；
- 本地 Web 管理 UI。

### 2. 优先吸收 GameAP 的“控制面板/代理分层”思路

SUS 已经有 loopback API 和进程 supervisor。可以在不引入整套 GameAP 的情况下，逐步加入：
- 明确的 engine instance ID；
- 生命周期状态机：configured → starting → ready → stopping → stopped / failed；
- 每个引擎独立的 health probe 和最近一次探测时间；
- 操作审计日志；
- 只允许本机调用的控制 API，远程访问必须另行完成 TLS、认证、权限和威胁建模。

这些是通用服务托管能力，不会让任何未经适配的游戏客户端自动兼容。

### 3. 用 Nakama 或 Colyseus 作为“原创游戏引擎”候选，而不是客户端兼容补丁

如果目标是验证 SUS 能托管真实、有客户端的游戏服务，最干净的路径是创建一个原创小型回合制/实时游戏客户端，并接入 Nakama 或 Colyseus。先在 Android Termux 验证依赖和内存，再把它包装为 SUS 的 engine profile。不要把它们宣传成星铁 5.0 适配器。

## 许可证与来源注意事项

- 当前 SUS 仓库未发现根目录 LICENSE 文件；在明确项目自身许可证前，不应复制或重新分发第三方源代码。
- GameAP 的 GitHub 组织信息标注 MIT；Nakama 官方页面标注 Apache-2.0；Colyseus 官方页面标注 MIT。
- March7thHoney 标注 AGPL-3.0；hsr-local 标注 GPL-3.0。若考虑复用代码，必须先评估许可证义务、依赖许可证和分发方式。本文只记录架构观察，不复制这些项目的代码。
- 第三方项目 README、发布页和许可证可能变化；实际采用前必须固定 commit/tag 并重新核对 LICENSE、NOTICE、依赖清单和构建目标。

## 本轮核对的公开资料

- GameAP: https://github.com/gameap/gameap
- GameAP organization/license metadata: https://github.com/GameAP
- Nakama: https://github.com/heroiclabs/nakama
- Nakama license/features: https://heroiclabs.com/nakama/
- Colyseus: https://github.com/colyseus/colyseus
- Colyseus license/features: https://colyseus.io/
- March7thHoney: https://github.com/Mar7thDev/March7thHoney
- March7thHoney releases: https://github.com/Mar7thDev/March7thHoney/releases
- hsr-local: https://github.com/lcxs1/hsr-local
- Himeko-Nova-SR: https://github.com/OrihaWeave/Himeko-Nova-SR

## 结论边界

本调研不证明任何第三方项目支持星铁 5.0，也不证明它们能在 Android 14 / Termux 运行。SUS 当前仍没有星铁 5.0 客户端连接实测证据。任何未来客户端兼容性工作必须先有明确授权、合法测试对象、精确客户端构建标识和可复现的测试报告。
