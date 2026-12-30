#if canImport(UIKit)
import UIKit
import UserNotifications

/// Hears from iOS about push: the device token, and notifications shown or tapped. The rules are in
/// `PushRegistration`; this only passes things on.
@MainActor
public final class PushDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate {
    /// Set once the app has made it. A tap that comes before waits here.
    public var registration: PushRegistration? {
        didSet {
            guard let registration, let tap = waitingTap else { return }
            waitingTap = nil
            registration.tapped(tap)
        }
    }
    /// Called when a notification arrives with the app in front, so the badges catch up at once.
    public var onArrival: () -> Void = {}
    private var waitingTap: PushTap?

    public func application(_ application: UIApplication, didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        UNUserNotificationCenter.current().delegate = self
        return true
    }

    public func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        guard let registration else { return }
        Task { await registration.received(token: deviceToken) }
    }

    public func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: any Error) {
        // Without a token there is nothing to send; it is asked for again at the next launch or sign-in.
    }

    public nonisolated func userNotificationCenter(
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
    public nonisolated func userNotificationCenter(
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
public final class SystemPush: PushSystem {
    public init() {}

    private var center: UNUserNotificationCenter { .current() }

    public func permission() async -> PushPermission {
        switch await center.notificationSettings().authorizationStatus {
        case .notDetermined: .notDetermined
        case .denied: .denied
        case .authorized, .provisional, .ephemeral: .allowed
        @unknown default: .denied
        }
    }

    public func requestPermission() async -> Bool {
        (try? await center.requestAuthorization(options: [.alert, .badge, .sound])) ?? false
    }

    public func register() { UIApplication.shared.registerForRemoteNotifications() }
    public func unregister() { UIApplication.shared.unregisterForRemoteNotifications() }
    public func removeDelivered() { center.removeAllDeliveredNotifications() }

    public func setBadge(_ count: Int) {
        let center = center
        Task { try? await center.setBadgeCount(count) }
    }
}
#endif
