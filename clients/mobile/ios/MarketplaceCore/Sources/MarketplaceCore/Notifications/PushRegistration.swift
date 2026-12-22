import Foundation
import Observation
import ProductExitKit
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

/// What to do with a tap: where to go, and which notification to mark read (nil when it wasn't theirs).
public struct PushOpening: Equatable, Sendable {
    public let link: AppLink
    public let notificationID: String?
}

/// `PUT` and `DELETE /api/v1/me/push-devices`.
public struct PushDevicesAPI: Sendable {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    /// Registering a token another account had moves it here.
    public func register(token: String, environment: PushEnvironment) async throws {
        struct Body: Encodable, Sendable {
            let token: String
            let environment: String
        }
        try await client.send(.put, "/api/v1/me/push-devices", body: Body(token: token, environment: environment.rawValue))
    }

    /// Only the caller's own; an unknown token is fine.
    public func remove(token: String) async throws {
        try await client.send(.delete, "/api/v1/me/push-devices/\(PathSegment.escaped(token))")
    }
}

/// Push notifications for whoever is signed in. Permission is asked only after a first offer, NDA signature, bid,
/// message or watch, with `explanation` first, and never again once answered. The token is sent for the account
/// signed in, and removed before signing out. A tap opens its link only for the account it was sent to.
@MainActor
@Observable
public final class PushRegistration {
    /// The one sentence before iOS's question.
    public nonisolated static let explanation = "Product Exit can tell you when there's news about your offers, bids, NDAs, "
        + "messages and the listings you watch, with a short alert that never shows what anyone wrote."

    public private(set) var permission = PushPermission.notDetermined
    /// Show `explanation`, then call `accept()` or `decline()`.
    public var isExplaining = false
    /// A tap waiting for `takeTap()`.
    public private(set) var pendingTap: PushTap?

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let system: any PushSystem
    @ObservationIgnored private let store: any PushStore
    @ObservationIgnored private let environment: PushEnvironment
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
        removalLimit: Duration = .seconds(4), now: @escaping @MainActor () -> Date = { Date() }
    ) {
        self.session = session
        self.system = system
        self.store = store
        self.environment = environment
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

    /// Call after a first offer, NDA signature, bid, message or watch.
    public func offerAfterAction() async {
        guard session.user != nil, !store.hasAsked, !isExplaining else { return }
        await refreshPermission()
        guard permission == .notDetermined, session.user != nil else { return }
        isExplaining = true
    }

    /// They read `explanation` and want them: iOS asks.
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
        let api = api, environment = environment
        let put = Task { try? await api.register(token: token, environment: environment) }
        registering = put
        let sent: Void? = await put.value
        if registering == put { registering = nil }
        // Asked again at the next launch or sign-in when it failed; dropped when they left meanwhile.
        guard sent != nil, session.user?.id == user else { return }
        registered = (token, user)
        if store.account?.userID != user { store.account = PushAccount(userID: user, since: now()) }
    }

    /// The conversation open on screen, set by its view while it shows.
    @ObservationIgnored public var threadOnScreen: String?

    /// Whether to show a push that arrives with the app in front: only for the account the phone is registered for,
    /// and not for the conversation already open, whose new message appears there.
    public func showsArriving(link: String?) -> Bool {
        guard let user = session.user?.id, let account = store.account, account.userID == user else { return false }
        if let link, let open = threadOnScreen, AppLink(path: link) == .thread(id: open) { return false }
        return true
    }

    public func tapped(_ tap: PushTap) { pendingTap = tap }

    /// Where the tapped push goes, once the saved sign-in has been checked. Home, saying nothing, when it was for
    /// another account or nobody is signed in.
    public func takeTap() -> PushOpening? {
        guard let tap = pendingTap else { return nil }
        if case .restoring = session.phase { return nil }
        pendingTap = nil
        guard let user = session.user?.id, let account = store.account, account.userID == user, tap.deliveredAt >= account.since
        else { return PushOpening(link: .home, notificationID: nil) }
        return PushOpening(link: AppLink(path: tap.link ?? ""), notificationID: tap.id)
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
