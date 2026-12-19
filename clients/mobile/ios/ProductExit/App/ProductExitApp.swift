import ProductExitKit
import SwiftUI

@main
struct ProductExitApp: App {
    private let configuration: APIConfiguration
    @State private var session: SessionModel

    init() {
        let configuration = APIConfiguration.fromMainBundle()
        self.configuration = configuration
        _session = State(initialValue: SessionModel(configuration: configuration, keychainService: "com.productexit.app"))
    }

    var body: some Scene {
        WindowGroup {
            RootView(client: session.client)
                .environment(session)
                .environment(\.apiBaseURL, configuration.baseURL)
                .tint(.brand)
                .task { await session.restore() }
        }
    }
}

extension EnvironmentValues {
    /// For files the API serves publicly, such as logos. Everything else goes through `APIClient`.
    @Entry var apiBaseURL = URL(string: "https://invalid.invalid")!
}
