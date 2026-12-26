// swift-tools-version:5.9
import PackageDescription

let package = Package(
    name: "DDRangeCore",
    platforms: [
        .iOS(.v15),
        .macOS(.v12)
    ],
    products: [
        .library(name: "DDRangeCore", targets: ["DDRangeCore"])
    ],
    targets: [
        .target(
            name: "DDRangeCore",
            path: "Sources/DDRangeCore"
        ),
        .testTarget(
            name: "DDRangeCoreTests",
            dependencies: ["DDRangeCore"],
            path: "Tests/DDRangeCoreTests"
        )
    ]
)
