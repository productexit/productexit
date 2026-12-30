import MarketplaceCore
import ProductExitKit
import UIKit

extension PushEnvironment {
    /// Debug builds are signed for APNs's sandbox (`aps-environment` development); Release builds, for TestFlight and
    /// the App Store, for production.
    static var ofThisBuild: PushEnvironment {
        #if DEBUG
        .sandbox
        #else
        .production
        #endif
    }
}

/// The sentence before iOS's question, as an alert above whatever is open: the action that led to it often happens
/// in a sheet, which a view underneath couldn't present over.
@MainActor
enum PushExplanation {
    static func present(_ push: PushRegistration) {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        guard let window = scenes.flatMap(\.windows).first(where: \.isKeyWindow), var top = window.rootViewController else {
            push.explanationNotShown()
            return
        }
        while let next = top.presentedViewController { top = next }
        guard !top.isBeingDismissed, !top.isBeingPresented else {
            push.explanationNotShown()
            return
        }
        let alert = UIAlertController(title: "Turn on notifications?", message: PushRegistration.explanation, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "Not now", style: .cancel) { _ in push.decline() })
        alert.addAction(UIAlertAction(title: "Continue", style: .default) { _ in Task { await push.accept() } })
        var shown = false
        top.present(alert, animated: true) { shown = true }
        // UIKit says nothing when it refuses to present: then nothing is recorded, and a later action may ask.
        Task {
            try? await Task.sleep(for: .seconds(2))
            if !shown, alert.presentingViewController == nil { push.explanationNotShown() }
        }
    }
}
