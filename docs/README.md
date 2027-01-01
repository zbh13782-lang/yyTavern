# 文档

[仓库首页](../README.md)介绍项目与运行方式。yyTavern 在 TauriTavern 2.5.0（TT）上增加 macOS 原生界面。原生迁移文档说明 MyGo 如何接入，宿主文档说明 TT 继续提供的服务和兼容契约。

## 常见任务

| 任务 | 阅读入口 |
| --- | --- |
| 了解原生迁移范围和进度 | [原生迁移索引](yyTavern/README.md) · [阶段验收](yyTavern/roadmap.md) · [组件交接表](yyTavern/handoff.md) |
| 构建和测试 macOS 原生应用 | [构建与验证命令](yyTavern/README.md#42-构建与验证命令) · [环境问题](yyTavern/README.md#41-环境与构建踩坑) |
| 配置开发环境、提交改动 | [技术栈与检查命令](TechStack.md) · [项目哲学](../CONTRIBUTING.md#项目哲学) · [测试准入](../CONTRIBUTING.md#测试准入) |
| 开发扩展、判断接口稳定性 | [扩展 API 目录](API/README.md) · [前端宿主契约](FrontendHostContract.md) |
| 在扩展中处理消息渲染与宏 | [ChatSurface 消息投影与资源释放](API/ChatSurface.md) · [宏注册与上下文求值](API/Macros.md) |
| 理解 Agent 的工作区、工具和运行过程 | [Agent 目录](Agent/README.md) |
| 按功能查实现与源码位置 | [模块目录](CurrentState/README.md) · [文件传输](CurrentState/FileTransfer.md) |

## 上游参考

### TT 宿主开发

- **Rust 开发者**可从[后端结构](BackendStructure.md)查 crate 职责、依赖方向、命令边界与数据布局。
- **WebView 开发者**可从[前端指南](FrontendGuide.md)查启动、路由与事件，从[无障碍指南](FrontendAccessibility.md)查键盘操作、焦点与控件标记。
- **平台维护者**按目标系统查阅 [Android](AndroidDevelopment.md)、[iOS](iOSDevelopment.md) 或 [OpenHarmony](OpenHarmonyDevelopment.md) 的构建与平台约束。

### TT 安装与分发

上游 TT 安装包来自发行页和软件源。版本检测见[更新渠道](CurrentState/UpdateChannels.md)，平台分发见 [Linux 软件源](CurrentState/LinuxRepository.md)与 [Windows 分发](CurrentState/WindowsDistribution.md)。macOS 原生应用的打包方法见上方构建入口。

## 维护文档

主题正文记录行为、决策与源码位置，字段和默认值引用源码。新增专题时更新所属目录，原生迁移状态统一维护在[交接表](yyTavern/handoff.md)。
