// swift-tools-version: 6.0
import PackageDescription

// The app's logic, apart from its screens, so `swift test` covers it on a Mac.
let package = Package(
    name: "AdminCore",
    platforms: [.iOS(.v18), .macOS(.v15)],
    products: [.library(name: "AdminCore", targets: ["AdminCore"])],
    dependencies: [.package(path: "../../shared/ProductExitKit")],
    targets: [
        .target(name: "AdminCore", dependencies: ["ProductExitKit"]),
        .testTarget(name: "AdminCoreTests", dependencies: ["AdminCore"]),
    ],
    swiftLanguageModes: [.v6]
)
