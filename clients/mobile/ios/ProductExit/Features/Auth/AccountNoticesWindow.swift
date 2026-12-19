import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Shows `AccountNotices.current` in a sheet above whatever is open. It has a window of its own, because the refused
/// request often comes from a sheet, and a view can't present over its child's. One for the whole app.
@MainActor
final class AccountNoticesWindow {
    private let notices: AccountNotices
    private let session: SessionModel
    private let baseURL: URL
    private var window: UIWindow?

    init(notices: AccountNotices, session: SessionModel, baseURL: URL) {
        self.notices = notices
        self.session = session
        self.baseURL = baseURL
    }

    /// Call when `notices.current` changes, and when the app comes to the foreground.
    func update() {
        if notices.current != nil {
            if window?.windowScene == nil { open() }
        } else if window != nil {
            // The sheet slides away first, then calls this. Here in case it doesn't.
            Task {
                try? await Task.sleep(for: .seconds(1))
                closeIfDone()
            }
        }
    }

    private func open() {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        // With none, the next time the app is active will do.
        guard let scene = scenes.first(where: { $0.activationState == .foregroundActive }) ?? scenes.first else { return }
        let root = UIHostingController(
            rootView: AccountNoticesSheet(notices: notices, session: session, onDismiss: { [weak self] in self?.closeIfDone() })
                .environment(\.apiBaseURL, baseURL)
                .tint(.brand)
        )
        root.view.backgroundColor = .clear
        let window = SheetWindow(windowScene: scene)
        window.windowLevel = .normal + 0.5 // under the two-factor prompt, which changing the address may need
        window.rootViewController = root
        window.makeKeyAndVisible()
        self.window = window
    }

    private func closeIfDone() {
        guard notices.current == nil else { return }
        window?.isHidden = true
        window = nil
    }
}

/// Lets touches through to the app while no sheet is up, so an empty one can never block it.
private final class SheetWindow: UIWindow {
    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        rootViewController?.presentedViewController == nil ? nil : super.hitTest(point, with: event)
    }
}

private struct AccountNoticesSheet: View {
    let notices: AccountNotices
    let session: SessionModel
    let onDismiss: () -> Void

    var body: some View {
        Color.clear
            .sheet(item: Binding(get: { notices.current }, set: { if $0 == nil { notices.dismiss() } }), onDismiss: onDismiss) { notice in
                Group {
                    switch notice {
                    case .updatedTerms: UpdatedTermsView(terms: notices.terms, session: session)
                    case .confirmEmail: ConfirmEmailView(confirmation: notices.confirmation, session: session)
                    }
                }
                .accessibilityAddTraits(.isModal) // or VoiceOver could reach the app's own window underneath
            }
    }
}
