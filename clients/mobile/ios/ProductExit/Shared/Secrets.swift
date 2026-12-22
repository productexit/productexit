import ProductExitKit
import SwiftUI
import UniformTypeIdentifiers

extension View {
    /// Covers the view whenever the app isn't in front, so that iOS's picture of it for the app switcher doesn't show it.
    func coveredInAppSwitcher() -> some View { modifier(CoveredInAppSwitcher()) }
}

private struct CoveredInAppSwitcher: ViewModifier {
    @Environment(\.scenePhase) private var scenePhase

    func body(content: Content) -> some View {
        content.overlay {
            if scenePhase != .active {
                ZStack {
                    Color.peSurface
                    Image(systemName: "lock.fill").font(.largeTitle).foregroundStyle(Color.peTextMuted)
                }
                .ignoresSafeArea()
                .accessibilityHidden(true)
                .transition(.identity)
            }
        }
    }
}

/// Copies something secret: for this device only, and not for long.
@MainActor
enum SecretPasteboard {
    static let minutes = 2

    static func copy(_ text: String) {
        UIPasteboard.general.setItems(
            [[UTType.utf8PlainText.identifier: text]],
            options: [.localOnly: true, .expirationDate: Date.now.addingTimeInterval(Double(minutes) * 60)]
        )
    }
}
