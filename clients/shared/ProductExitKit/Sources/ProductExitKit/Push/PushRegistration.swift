import Foundation
import Observation
import Synchronization

/// What the person allowed in iOS's notification settings.
public enum PushPermission: Sendable, Equatable {
    /// Never asked: iOS shows nothing for the app in Settings yet.
    case notDetermined
    case denied
    /// Allowed, including quietly (provisional).
    case allowed

    /// Account's "Push notifications" row.
    public var label: String {
        switch self {
        case .notDetermined: "Not set up"
        case .denied: "Off"
        case .allowed: "On"
        }
    }
}

/// Which APNs the token belongs to: development builds are signed for the sandbox, App Store and TestFlight builds
/// for production.
public enum PushEnvironment: String, Sendable {
    case sandbox, production

    /// From the provisioning profile inside the app (`embedded.mobileprovision`): an app installed from Xcode gets
    /// sandbox tokens even in a Release build. The App Store removes the profile, so none means production.
    public static func ofProfile(_ data: Data?) -> PushEnvironment {
        // A signed envelope around a property list, which is readable as it is.
        guard let data, let start = data.range(of: Data("<plist".utf8)),
              let end = data.range(of: Data("</plist>".utf8), in: start.lowerBound..<data.endIndex),
              let plist = try? PropertyListSerialization.propertyList(from: data[start.lowerBound..<end.upperBound], format: nil),
              let entitlements = (plist as? [String: Any])?["Entitlements"] as? [String: Any]
        else { return .production }
        return entitlements["aps-environment"] as? String == "development" ? .sandbox : .production
    }

    /// This app's, as it was installed.
    public static var ofThisInstall: PushEnvironment {
        ofProfile(Bundle.main.url(forResource: "embedded", withExtension: "mobileprovision").flatMap { try? Data(contentsOf: $0) })
    }
}

/// Which app the phone's token is for: each hears only its own.
public enum PushApp: String, Sendable {
    case marketplace, admin
}

/// The parts of iOS push that the app uses, so the rules can be tested on the Mac. The app's is `UserNotifications`
/// and `UIApplication`.
@MainActor
public protocol PushSystem: AnyObject {
    func permission() async -> PushPermission
    /// iOS's own question. True when allowed.
    func requestPermission() async -> Bool
    /// Asks for the device token; it arrives through `PushRegistration.received(token:)`.
    func register()
    func unregister()
    /// Takes what was shown in Notification Center away.
    func removeDelivered()
    func setBadge(_ count: Int)
}

/// Whose pushes this phone is registered for, and since when: a push delivered before then was for someone else.
public struct PushAccount: Codable, Equatable, Sendable {
    public let userID: String
    public let since: Date

    public init(userID: String, since: Date) {
        self.userID = userID
        self.since = since
    }
}

/// What survives a relaunch.
@MainActor
public protocol PushStore: AnyObject {
    /// The last device token sent to the server, to remove when signing out.
    var token: String? { get set }
    var account: PushAccount? { get set }
    /// Whether the person was asked, whatever they answered.
    var hasAsked: Bool { get set }
}

/// `PushStore` in the app's own defaults. A device token isn't a secret, but it is never printed.
@MainActor
public final class DefaultsPushStore: PushStore {
    private let defaults: UserDefaults

    public init(defaults: UserDefaults = .standard) { self.defaults = defaults }

    public var token: String? {
        get { defaults.string(forKey: "push.token") }
        set { defaults.set(newValue, forKey: "push.token") }
    }

    public var account: PushAccount? {
        get { defaults.data(forKey: "push.account").flatMap { try? JSONDecoder().decode(PushAccount.self, from: $0) } }
        set { defaults.set(newValue.flatMap { try? JSONEncoder().encode($0) }, forKey: "push.account") }
    }

    public var hasAsked: Bool {
        get { defaults.bool(forKey: "push.asked") }
        set { defaults.set(newValue, forKey: "push.asked") }
    }
}

/// A push someone tapped: its `link` and `id`, and when it reached the phone.
public struct PushTap: Equatable, Sendable {
    public let link: String?
    public let id: String?
    public let deliveredAt: Date

    public init(link: String?, id: String?, deliveredAt: Date) {
        self.link = link
        self.id = id
        self.deliveredAt = deliveredAt
    }

    /// From the notification's payload, which the server fills with `link` and `id` next to `aps`.
    public init(userInfo: [AnyHashable: Any], deliveredAt: Date) {
        self.init(link: userInfo["link"] as? String, id: userInfo["id"] as? String, deliveredAt: deliveredAt)
    }
}

/// A page that shows the news of some pushes by itself.
public struct PushScreen {
    public let id: String
    public let shows: @MainActor (_ link: String) -> Bool

    public init(id: String, shows: @escaping @MainActor (_ link: String) -> Bool) {
        self.id = id
        self.shows = shows
    }
}

/// A tap to act on. Both are nil when it wasn't for the person signed in.
public struct PushArrival: Equatable, Sendable {
    public let link: String?
    public let id: String?

    public init(link: String?, id: String?) {
        self.link = link
        self.id = id
    }
}

/// `PUT` and `DELETE /api/v1/me/push-devices`.
public struct PushDevicesAPI: Sendable {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    /// Registering a token another account had moves it here.
    public func register(token: String, environment: PushEnvironment, app: PushApp = .marketplace) async throws {
        struct Body: Encodable, Sendable {
            let token: String
            let environment: String
            /// Left out for the marketplace, which the server takes it to mean.
            let app: String?
        }
        try await client.send(.put, "/api/v1/me/push-devices", body: Body(
            token: token, environment: environment.rawValue, app: app == .marketplace ? nil : app.rawValue
        ))
    }

    /// Only the caller's own; an unknown token is fine. It is hex, so it goes in the path as it is.
    public func remove(token: String) async throws {
        try await client.send(.delete, "/api/v1/me/push-devices/\(token)")
    }
}

/// Push notifications for whoever is signed in. Permission is asked when the person asks for them (`accept()`), or once
/// after something they did (`offerAfterAction()`), with a sentence of the app's own first. The token is sent for the account
/// signed in, and removed before signing out. A tap opens its link only for the account it was sent to.
@MainActor
@Observable
public final class PushRegistration {
    public private(set) var permission = PushPermission.notDetermined
    /// The server didn't take this phone, so nothing reaches it. `refreshPermission()` tries again.
    public private(set) var registrationFailed = false
    /// Show why, then call `accept()` or `decline()`.
    public var isExplaining = false
    /// A tap waiting for `takeTap()`.
    public private(set) var pendingTap: PushTap?

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let system: any PushSystem
    @ObservationIgnored private let store: any PushStore
    @ObservationIgnored private let environment: PushEnvironment
    @ObservationIgnored private let app: PushApp
    @ObservationIgnored private let api: PushDevicesAPI
    @ObservationIgnored private let removalLimit: Duration
    @ObservationIgnored private let now: @MainActor () -> Date
    /// Who the session belonged to when last seen.
    @ObservationIgnored private var lastUser: String?
    /// Who a token was last asked for.
    @ObservationIgnored private var registeringFor: String?
    /// The token and account the server last confirmed.
    @ObservationIgnored private var registered: (token: String, userID: String)?
    /// A `PUT` still on its way. Signing out waits for it, so the removal comes after it.
    @ObservationIgnored private var registering: Task<Void?, Never>?

    /// - Parameter removalLimit: how long signing out waits for the server to remove the token.
    public init(
        session: SessionModel, system: any PushSystem, store: any PushStore, environment: PushEnvironment,
        app: PushApp = .marketplace, removalLimit: Duration = .seconds(4), now: @escaping @MainActor () -> Date = { Date() }
    ) {
        self.session = session
        self.system = system
        self.store = store
        self.environment = environment
        self.app = app
        self.removalLimit = removalLimit
        self.now = now
        api = PushDevicesAPI(client: session.client)
    }

    /// Call once: from then on every sign-out the app makes removes the token first.
    public func start() {
        session.beforeSigningOut { [weak self] user in await self?.signingOut(user) }
    }

    /// Call when the session's phase changes.
    public func sessionChanged() async {
        switch session.phase {
        case .restoring, .offline, .mfaRequired:
            return
        case .signedOut:
            // Also when the server ended it (expired, suspended): nothing of theirs stays on screen.
            lastUser = nil
            registeringFor = nil
            registrationFailed = false
            registered = nil
            if store.account != nil { forgetAccount() }
        case .signedIn(let user):
            guard user.id != lastUser else { return }
            lastUser = user.id
            if let account = store.account, account.userID != user.id { forgetAccount() }
            await refreshPermission()
        }
    }

    /// Reads the setting again, such as back from Settings, and registers when it is on.
    public func refreshPermission() async {
        permission = await system.permission()
        guard permission == .allowed, let user = session.user?.id, registeringFor != user else { return }
        registeringFor = user
        system.register()
    }

    /// Call after the first things someone does that they will want to hear about. Asks once.
    public func offerAfterAction() async {
        guard session.user != nil, !store.hasAsked, !isExplaining else { return }
        await refreshPermission()
        guard permission == .notDetermined, session.user != nil else { return }
        isExplaining = true
    }

    /// They want them: iOS asks.
    public func accept() async {
        isExplaining = false
        store.hasAsked = true
        _ = await system.requestPermission()
        await refreshPermission()
    }

    public func decline() {
        isExplaining = false
        store.hasAsked = true
    }

    /// The alert couldn't be shown (no window, or something else was on screen). Nothing is recorded, so the next
    /// first-time action may ask.
    public func explanationNotShown() { isExplaining = false }

    /// The token from iOS.
    public func received(token data: Data) async {
        let token = data.map { String(format: "%02x", $0) }.joined()
        store.token = token
        guard let user = session.user?.id, registered.map({ $0 != (token, user) }) ?? true else { return }
        let api = api, environment = environment, app = app
        let put = Task { try? await api.register(token: token, environment: environment, app: app) }
        registering = put
        let sent: Void? = await put.value
        if registering == put { registering = nil }
        guard session.user?.id == user else { return } // they left meanwhile
        registrationFailed = sent == nil
        guard sent != nil else {
            // So that coming back to the app tries again.
            registeringFor = nil
            return
        }
        registered = (token, user)
        if store.account?.userID != user { store.account = PushAccount(userID: user, since: now()) }
    }

    /// The page open on screen, set by its view while it shows.
    @ObservationIgnored public var screen: PushScreen?

    /// Whether to show a push that arrives with the app in front: only for the account the phone is registered for,
    /// and not for the page already open, whose news appears there.
    public func showsArriving(link: String?) -> Bool {
        guard let user = session.user?.id, let account = store.account, account.userID == user else { return false }
        if let link, let screen, screen.shows(link) { return false }
        return true
    }

    public func tapped(_ tap: PushTap) { pendingTap = tap }

    /// The tapped push, once the saved sign-in has been checked. Empty, saying nothing, when it was for another account
    /// or nobody is signed in.
    public func takeArrival() -> PushArrival? {
        guard let tap = pendingTap else { return nil }
        if case .restoring = session.phase { return nil }
        pendingTap = nil
        guard let user = session.user?.id, let account = store.account, account.userID == user, tap.deliveredAt >= account.since
        else { return PushArrival(link: nil, id: nil) }
        return PushArrival(link: tap.link, id: tap.id)
    }

    /// The app icon's number: unread activity, or none signed out.
    public func showBadge(_ unread: Int) { system.setBadge(session.user == nil ? 0 : unread) }

    // MARK: Plumbing

    private func signingOut(_ user: User) async {
        let put = registering, token = store.token, api = api
        await Self.within(removalLimit) {
            _ = await put?.value
            if let token { try? await api.remove(token: token) }
        }
        registering = nil
        system.unregister()
        store.token = nil
        registered = nil
        registeringFor = nil
        lastUser = nil
        forgetAccount()
    }

    private func forgetAccount() {
        store.account = nil
        system.removeDelivered()
        system.setBadge(0)
    }

    /// Runs `work`, waiting no longer than `limit` even if it ignores cancellation: it is cancelled then, and left to
    /// finish on its own.
    nonisolated static func within(_ limit: Duration, _ work: @escaping @Sendable () async -> Void) async {
        let done = Mutex(false)
        await withCheckedContinuation { (finished: CheckedContinuation<Void, Never>) in
            @Sendable func finish() {
                let first = done.withLock { already in
                    defer { already = true }
                    return !already
                }
                if first { finished.resume() }
            }
            // Off the main actor, so a busy one can't stretch the limit.
            let running = Task.detached {
                await work()
                finish()
            }
            Task.detached {
                try? await Task.sleep(for: limit)
                running.cancel()
                finish()
            }
        }
    }
}

extension PushRegistration: CustomStringConvertible, CustomReflectable {
    /// Never the token.
    public nonisolated var description: String { "PushRegistration" }
    public nonisolated var customMirror: Mirror { Mirror(self, children: [:]) }
}
