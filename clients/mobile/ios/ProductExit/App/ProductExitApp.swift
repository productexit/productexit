import MarketplaceCore
import ProductExitKit
import SwiftUI

@main
struct ProductExitApp: App {
    @UIApplicationDelegateAdaptor private var delegate: PushDelegate
    private let configuration: APIConfiguration
    @State private var session: SessionModel
    @State private var notices: AccountNotices
    @State private var noticesWindow: AccountNoticesWindow
    @State private var settings: NotificationSettings
    @State private var push: PushRegistration

    init() {
        DataExport.removeLeftovers()
        ProtectedFile.removeAll() // files a crash or a kill left open
        let configuration = APIConfiguration.fromMainBundle()
        self.configuration = configuration
        let session = SessionModel(configuration: configuration, keychainService: "com.productexit.app")
        let notices = AccountNotices(session: session)
        _session = State(initialValue: session)
        _settings = State(initialValue: NotificationSettings(session: session))
        let push = PushRegistration(session: session, system: SystemPush(), store: DefaultsPushStore(), environment: .ofThisBuild)
        push.start()
        _push = State(initialValue: push)
        _notices = State(initialValue: notices)
        _noticesWindow = State(initialValue: AccountNoticesWindow(
            notices: notices, session: session, baseURL: configuration.baseURL
        ))
    }

    var body: some Scene {
        WindowGroup {
            RootView(session: session, notices: notices, noticesWindow: noticesWindow, settings: settings, push: push, delegate: delegate)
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
