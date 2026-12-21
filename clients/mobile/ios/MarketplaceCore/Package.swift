// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "MarketplaceCore",
    // macOS only so `swift test` runs without a simulator.
    platforms: [.iOS(.v18), .macOS(.v15)],
    products: [.library(name: "MarketplaceCore", targets: ["MarketplaceCore"])],
    dependencies: [.package(path: "../../../shared/ProductExitKit")],
    targets: [
        .target(name: "MarketplaceCore", dependencies: ["ProductExitKit"]),
        .testTarget(
            name: "MarketplaceCoreTests", dependencies: ["MarketplaceCore"],
            // Answers captured from a real API with demo data.
            resources: [.copy("Listing/Fixtures")]
        ),
    ],
    swiftLanguageModes: [.v6]
)
