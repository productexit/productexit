import MarketplaceCore
import SwiftUI
import UIKit
import UserNotifications

/// Hears from iOS about push: the device token, and notifications shown or tapped. The rules are in
/// `PushRegistration`; this only passes things on.
@MainActor
final class PushDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate {
    /// Set once the app has made it. A tap that comes before waits here.
    var registration: PushRegistration? {
        didSet {
            guard let registration, let tap = waitingTap else { return }
            waitingTap = nil
            registration.tapped(tap)
        }
    }
    /// Called when a notification arrives with the app in front, so the badges catch up at once.
    var onArrival: () -> Void = {}
    private var waitingTap: PushTap?

    func application(_ application: UIApplication, didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        UNUserNotificationCenter.current().delegate = self
        return true
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        guard let registration else { return }
        Task { await registration.received(token: deviceToken) }
    }

    func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: any Error) {
        // Without a token there is nothing to send; it is asked for again at the next launch or sign-in.
    }

    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter, willPresent notification: UNNotification
    ) async -> UNNotificationPresentationOptions {
        let link = notification.request.content.userInfo["link"] as? String
        let shows = await MainActor.run {
            onArrival()
            return registration?.showsArriving(link: link) ?? false
        }
        // Nothing for an account that isn't the one signed in here.
        return shows ? [.banner, .list, .badge, .sound] : []
    }

    /// Not the `async` form: Swift would call the completion handler off the main thread, and UIKit, which takes the
    /// app's snapshot in it, ends the app there ("Call must be made on main thread").
    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
        withCompletionHandler completionHandler: @escaping () -> Void
    ) {
        let tap = response.actionIdentifier == UNNotificationDefaultActionIdentifier
            ? PushTap(userInfo: response.notification.request.content.userInfo, deliveredAt: response.notification.date)
            : nil
        nonisolated(unsafe) let done = completionHandler // called once, below, and nowhere else
        Task { @MainActor in
            if let tap {
                if let registration { registration.tapped(tap) } else { waitingTap = tap }
            }
            done()
        }
    }
}

/// iOS's notifications, for `PushRegistration`.
@MainActor
final class SystemPush: PushSystem {
    private var center: UNUserNotificationCenter { .current() }

    func permission() async -> PushPermission {
        switch await center.notificationSettings().authorizationStatus {
        case .notDetermined: .notDetermined
        case .denied: .denied
        case .authorized, .provisional, .ephemeral: .allowed
        @unknown default: .denied
        }
    }

    func requestPermission() async -> Bool {
        (try? await center.requestAuthorization(options: [.alert, .badge, .sound])) ?? false
    }

    func register() { UIApplication.shared.registerForRemoteNotifications() }
    func unregister() { UIApplication.shared.unregisterForRemoteNotifications() }
    func removeDelivered() { center.removeAllDeliveredNotifications() }

    func setBadge(_ count: Int) {
        let center = center
        Task { try? await center.setBadgeCount(count) }
    }
}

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
