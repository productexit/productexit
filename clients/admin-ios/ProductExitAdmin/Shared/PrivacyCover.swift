import ProductExitKit
import SwiftUI

extension View {
    /// Hides a screen that shows a credential while the app isn't in front, so it isn't in the app switcher's picture.
    func coveredInAppSwitcher() -> some View { modifier(PrivacyCover()) }
}

private struct PrivacyCover: ViewModifier {
    @Environment(\.scenePhase) private var phase

    func body(content: Content) -> some View {
        content.overlay {
            if phase != .active { Color.pePage.ignoresSafeArea().overlay { Image(systemName: "lock.fill").font(.largeTitle).foregroundStyle(Color.peTextMuted) } }
        }
    }
}
