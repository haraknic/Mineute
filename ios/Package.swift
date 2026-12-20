// swift-tools-version: 5.9
import PackageDescription

// Keep address validation testable without booting a Simulator.
let package = Package(
    name: "MineuteHosts",
    targets: [
        .target(name: "MineuteHosts", path: "Host"),
        .testTarget(name: "MineuteHostTests", dependencies: ["MineuteHosts"], path: "Tests")
    ]
)
