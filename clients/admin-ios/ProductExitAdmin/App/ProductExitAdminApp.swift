import AdminCore
import ProductExitKit
import SwiftUI

@main
struct ProductExitAdminApp: App {
    @UIApplicationDelegateAdaptor private var delegate: PushDelegate
    @State private var model: SessionModel
    @State private var push: PushRegistration

    init() {
        DocumentButton.discardAll()
        let model = SessionModel(
            configuration: .fromMainBundle(),
            keychainService: "com.productexit.admin",
            rejecting: { StaffAccess.rejection(for: $0) }
        )
        let push = PushRegistration(
            session: model, system: SystemPush(), store: DefaultsPushStore(), environment: .ofThisInstall, app: .admin
        )
        push.start()
        _model = State(initialValue: model)
        _push = State(initialValue: push)
    }

    var body: some Scene {
        WindowGroup {
            RootView(model: model, push: push)
                .environment(push)
                .task { delegate.registration = push }
                .tint(.brand)
        }
    }
}
