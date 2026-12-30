import ProductExitKit
import SwiftUI

/// Signed in or not, and everything in between.
struct RootView: View {
    let model: SessionModel
    let push: PushRegistration
    @Environment(\.scenePhase) private var scenePhase

    var body: some View {
        // A stack rather than a Group, so `.task` belongs to one view that stays while the phase changes.
        ZStack {
            switch model.phase {
            case .restoring:
                ProgressView("Loading")
            case .signedOut, .mfaRequired:
                SignInView(model: model, title: "Admin log in", subtitle: "For support and admin staff.")
            case .signedIn(let user):
                // A different person gets fresh screens, with none of the last one's data.
                MainTabs(model: model, user: user).id(user.id)
            case .offline(let message):
                MessageView(title: "You're offline", message: message, systemImage: "wifi.slash", retry: model.restore)
            }
        }
        .task { await model.restore() }
        .onChange(of: model.phase, initial: true) { Task { await push.sessionChanged() } }
        // They may have changed it in Settings.
        .onChange(of: scenePhase) { if scenePhase == .active { Task { await push.refreshPermission() } } }
    }
}
