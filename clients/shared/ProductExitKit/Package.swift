// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "ProductExitKit",
    // macOS only so `swift test` runs without a simulator.
    platforms: [.iOS(.v18), .macOS(.v15)],
    products: [.library(name: "ProductExitKit", targets: ["ProductExitKit"])],
    targets: [
        .target(name: "ProductExitKit", resources: [.copy("Resources/Fonts")]),
        .testTarget(name: "ProductExitKitTests", dependencies: ["ProductExitKit"]),
    ],
    swiftLanguageModes: [.v6]
)
