# App/（iOS Xcode 工程预留位置）

本目录预留给未来的 iOS App 展示层与 Xcode 工程文件：

- 当前只有 `RangeApp.swift`（SwiftUI 入口草案）与本说明，不参与顶层 `Package.swift` 的编译（SPM target 路径已限定为 `Sources/DDRangeCore`）。
- 推荐未来在 macOS/Xcode 中新建 iOS App target 时，将 `.xcodeproj` 放在本目录，或者放在仓库独立的 `ios-app/` 目录并引用上级 `Package.swift`。
- 若 `.xcodeproj` 放在本目录：不要把它命名为与 `Sources/DDRangeCore` 冲突的结构，也不要把整个目录改为 Package target。
- `RangeApp.swift` 中的 `@main` 只有在你将它加入 Xcode App target 且移除/替换 Xcode 自动生成的 `@main` 入口后才应参与 App target 编译；用 `#if canImport(SwiftUI)` 包裹是为了避免非 Apple 平台直接误编译时报找不到 SwiftUI。

详见上级 `../README.md` 的 Xcode 接入步骤、ATS 明文配置与证书绑定说明。
