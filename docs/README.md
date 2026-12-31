# 文档

yyTavern 的迁移决策、架构边界与当前进度以 [yyTavern](yyTavern/README.md) 为唯一入口。本页不复制那些事实。

下面索引本仓库仍在使用的 TauriTavern 宿主文档，涵盖 WebView、插件、数据布局、权限与平台契约。宿主安装包的检测与发布说明在 [更新渠道](CurrentState/UpdateChannels.md)、[Linux 分发](CurrentState/LinuxRepository.md) 与 [Windows 分发](CurrentState/WindowsDistribution.md)；安装来源是上游 TauriTavern 的 Release 与软件源。yyTavern 原生界面的构建记录在 yyTavern 文档中。

## 上游参考

先看 [项目哲学](../CONTRIBUTING.md#项目哲学)，了解项目如何处理兼容性、复杂度和维护成本。随后按工作方向选择入口：

| 方向 | 文档 |
| --- | --- |
| 仓库技术栈与开发检查 | [技术栈](TechStack.md) |
| Rust 服务与 crate 边界 | [后端结构](BackendStructure.md) |
| 前端启动、路由与集成 | [前端指南](FrontendGuide.md) |
| 前端和扩展可观察的宿主行为 | [宿主契约](FrontendHostContract.md) |
| 编写扩展 | [扩展 API](API/README.md) |
| 理解或修改 Agent | [Agent](Agent/README.md) |
| 文件导入、导出与暂存 | [文件传输](CurrentState/FileTransfer.md) |
| 查找某个模块的实现 | [模块文档](CurrentState/README.md) |
| Android / iOS / OpenHarmony 开发 | [Android](AndroidDevelopment.md)、[iOS](iOSDevelopment.md)、[OpenHarmony](OpenHarmonyDevelopment.md) |

Agent 文档从文件、工作区、循环和日志讲起，再说明多 Agent 如何通过任务与结果协作。配置、工具、脚本和 API 可按需要继续查阅。

## 维护文档

每个主题保留一个主要入口，正文说明用途、工作方式和源码位置。接口用法放在 API 文档，字段与默认值引用源码。行为变化时更新所属主题，删除已经过时的说明。yyTavern 的进度只写在 `docs/yyTavern/`。
