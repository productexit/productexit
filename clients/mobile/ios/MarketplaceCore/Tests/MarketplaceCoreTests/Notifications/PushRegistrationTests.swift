import Foundation
import Testing
@testable import MarketplaceCore
@testable import ProductExitKit

private let devices = "/api/v1/me/push-devices"
private let tokenBytes = Data([0xAB, 0x01, 0xFF, 0x10])
private let token = "ab01ff10"

/// iOS, as far as push goes: what the person allowed, and what the app asked of it.
@MainActor
private final class FakePushSystem: PushSystem {
    var current = PushPermission.notDetermined
    /// What the person answers when asked.
    var answer = true
    private(set) var asked = 0
    private(set) var registered = 0
    private(set) var unregistered = 0
    private(set) var cleared = 0
    private(set) var badges: [Int] = []

    func permission() async -> PushPermission { current }
    func requestPermission() async -> Bool {
        asked += 1
        current = answer ? .allowed : .denied
        return answer
    }
    func register() { registered += 1 }
    func unregister() { unregistered += 1 }
    func removeDelivered() { cleared += 1 }
    func setBadge(_ count: Int) { badges.append(count) }
}

@MainActor
private final class MemoryPushStore: PushStore {
    var token: String?
    var account: PushAccount?
    var hasAsked = false
}

/// A time the test moves.
@MainActor
private final class PushClock {
    var now = Date(timeIntervalSince1970: 1_000_000)
    func advance(_ seconds: TimeInterval) { now += seconds }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct PushRegistrationTests {
    private let server = FakeServer()
    private let system = FakePushSystem()
    private let store = MemoryPushStore()
    private let time = PushClock()

    init() {
        server[devices] = HTTPResponse(status: 204)
        server["\(devices)/\(token)"] = HTTPResponse(status: 204)
    }

    private func registration(_ session: SessionModel, environment: PushEnvironment = .sandbox) -> PushRegistration {
        let push = PushRegistration(
            session: session, system: system, store: store, environment: environment,
            removalLimit: .milliseconds(200), now: { [time] in time.now }
        )
        push.start()
        return push
    }

    private func signedInWithPush(_ id: String = "u1") async -> (SessionModel, PushRegistration) {
        system.current = .allowed
        let session = await server.signedIn(id)
        let push = registration(session)
        await push.sessionChanged()
        await push.received(token: tokenBytes)
        return (session, push)
    }

    // MARK: Asking

    @Test func neverAskedAtLaunch() async {
        let push = registration(await server.signedIn())
        await push.sessionChanged()
        await push.refreshPermission()
        #expect(system.asked == 0 && !push.isExplaining && system.registered == 0 && push.permission == .notDetermined)
    }

    /// After a first offer, NDA, bid, message or watch: one sentence on what is sent, then iOS's own question.
    @Test func askedAfterAFirstActionWithASentenceFirst() async {
        let push = registration(await server.signedIn())
        await push.sessionChanged()
        await push.offerAfterAction()
        #expect(push.isExplaining && system.asked == 0)
        #expect(PushRegistration.explanation.contains("never shows what anyone wrote"))
        #expect(PushRegistration.explanation.filter { $0 == "." }.count == 1)

        await push.accept()
        #expect(!push.isExplaining && system.asked == 1 && system.registered == 1 && push.permission == .allowed)

        await push.received(token: tokenBytes)
        #expect(server.bodies(to: devices) as NSArray == [["token": token, "environment": "sandbox"]] as NSArray)
        #expect(store.token == token && store.account == PushAccount(userID: "u1", since: time.now))

        // Never again.
        await push.offerAfterAction()
        #expect(!push.isExplaining && system.asked == 1)
    }

    @Test func notAskedAgainOnceDeclined() async {
        let push = registration(await server.signedIn())
        await push.sessionChanged()
        await push.offerAfterAction()
        push.decline()
        #expect(!push.isExplaining && system.asked == 0 && store.hasAsked)
        await push.offerAfterAction()
        #expect(!push.isExplaining)

        // Nor when iOS was answered "Don't Allow".
        let other = MemoryPushStore()
        system.answer = false
        let again = PushRegistration(session: await server.signedIn("u2"), system: system, store: other, environment: .sandbox)
        await again.sessionChanged()
        await again.offerAfterAction()
        await again.accept()
        #expect(again.permission == .denied && system.registered == 0)
        await again.offerAfterAction()
        #expect(!again.isExplaining)
    }

    /// The alert couldn't be shown (no window, or something else on screen): nothing is recorded, so it can be asked later.
    @Test func anAlertThatWasNeverShownAsksAgainLater() async {
        let push = registration(await server.signedIn())
        await push.sessionChanged()
        await push.offerAfterAction()
        push.explanationNotShown()
        #expect(!push.isExplaining && !store.hasAsked && system.asked == 0)
        await push.offerAfterAction()
        #expect(push.isExplaining)
    }

    @Test func signedOutNothingIsAsked() async {
        let session = server.session()
        await session.restore()
        let push = registration(session)
        await push.offerAfterAction()
        #expect(!push.isExplaining)
    }

    /// Such as staff who turn two-factor on after the first try, or a lost connection.
    @Test func aRefusedPhoneIsTriedAgainOnComingBack() async {
        server[devices] = HTTPResponse(status: 403)
        let (_, push) = await signedInWithPush()
        #expect(push.registrationFailed && store.account == nil && system.registered == 1)

        server[devices] = HTTPResponse(status: 204)
        await push.refreshPermission()
        #expect(system.registered == 2)
        await push.received(token: tokenBytes)
        #expect(!push.registrationFailed && store.account?.userID == "u1")
        await push.refreshPermission()
        #expect(system.registered == 2)
    }

    @Test func productionBuildsSayProduction() async {
        system.current = .allowed
        let push = registration(await server.signedIn(), environment: .production)
        await push.sessionChanged()
        #expect(system.registered == 1)
        await push.received(token: tokenBytes)
        #expect(server.bodies(to: devices).last?["environment"] as? String == "production")
        await push.received(token: tokenBytes) // iOS says it again: nothing new to send
        #expect(server.requests(to: devices).count == 1)
    }

    // MARK: Leaving

    @Test func theTokenIsRemovedBeforeSigningOut() async {
        let (session, push) = await signedInWithPush()
        await session.signOut()
        withExtendedLifetime(push) {}
        let removal = server.requests(to: "\(devices)/\(token)")
        #expect(removal.count == 1 && removal.first?.httpMethod == "DELETE")
        #expect(removal.first?.value(forHTTPHeaderField: "Authorization") == "Bearer a-u1")
        #expect(system.unregistered == 1 && system.cleared >= 1 && system.badges.last == 0)
        #expect(store.token == nil && store.account == nil)
    }

    @Test func aSlowServerDoesNotHoldUpSigningOut() async {
        let (session, push) = await signedInWithPush()
        server.hold("\(devices)/\(token)")
        await session.signOut()
        withExtendedLifetime(push) {}
        #expect(session.phase == .signedOut(message: nil) && system.unregistered == 1)
        server.release("\(devices)/\(token)")
    }

    /// A registration still on its way finishes before the removal, so it can't put the leaving account back.
    @Test func aRegistrationInFlightIsRemovedAfterItLands() async {
        system.current = .allowed
        let session = await server.signedIn()
        let push = PushRegistration(
            session: session, system: system, store: store, environment: .sandbox, removalLimit: .seconds(5), now: { [time] in time.now }
        )
        push.start()
        await push.sessionChanged()
        server.hold(devices)
        let registering = Task { await push.received(token: tokenBytes) }
        await server.waitForRequest(to: devices)
        let leaving = Task { await session.signOut() }
        try? await Task.sleep(for: .milliseconds(50))
        #expect(server.requests(to: "\(devices)/\(token)").isEmpty)
        server.release(devices)
        await registering.value
        await leaving.value
        #expect(server.requests(to: "\(devices)/\(token)").count == 1)
        #expect(store.account == nil && store.token == nil)
    }

    /// Registering from the next account moves the token to it on the server; what was shown for the last one goes.
    @Test func anotherAccountTakesTheToken() async {
        let (session, push) = await signedInWithPush("u1")
        await session.signOut()
        await server.signIn("u2", to: session)
        await push.sessionChanged()
        #expect(system.registered == 2)
        time.advance(60)
        await push.received(token: tokenBytes)
        #expect(server.requests(to: devices).last?.value(forHTTPHeaderField: "Authorization") == "Bearer a-u2")
        #expect(store.account == PushAccount(userID: "u2", since: time.now))
    }

    /// The server ended the session (expired, suspended): nothing of theirs stays on the phone.
    @Test func aSessionThatEndsElsewhereClearsWhatWasShown() async {
        let (session, push) = await signedInWithPush()
        server["/api/v1/me/conversations"] = .error(401, "UNAUTHORIZED", "Your session has expired.")
        server["/api/v1/auth/refresh"] = .error(401, "UNAUTHORIZED", "Your session has expired.")
        try? await session.client.send(.get, "/api/v1/me/conversations")
        await push.sessionChanged()
        #expect(session.user == nil)
        #expect(system.cleared >= 1 && system.badges.last == 0 && store.account == nil)
        #expect(server.requests(to: "\(devices)/\(token)").isEmpty) // no session to remove it with: the server stops pushing
    }

    // MARK: Taps

    @Test func aTapOpensItsLinkForTheAccountItWasFor() async {
        let (session, push) = await signedInWithPush()
        time.advance(30)
        push.tapped(PushTap(link: "/messages/c1", id: "n1", deliveredAt: time.now))
        #expect(push.takeTap() == PushOpening(link: .thread(id: "c1"), notificationID: "n1"))
        #expect(push.takeTap() == nil)
        _ = session
    }

    @Test func aTapForAnotherAccountOpensHome() async {
        let (session, push) = await signedInWithPush("u1")
        time.advance(30)
        let forFirst = PushTap(link: "/messages/c1", id: "n1", deliveredAt: time.now)
        await session.signOut()
        // Signed out: Home, and nothing said.
        push.tapped(forFirst)
        #expect(push.takeTap() == PushOpening(link: .home, notificationID: nil))

        // Someone else signed in since it came.
        await server.signIn("u2", to: session)
        await push.sessionChanged()
        time.advance(30)
        await push.received(token: tokenBytes)
        push.tapped(forFirst)
        #expect(push.takeTap() == PushOpening(link: .home, notificationID: nil))
        // Theirs works.
        time.advance(30)
        push.tapped(PushTap(link: "/watchlist", id: "n2", deliveredAt: time.now))
        #expect(push.takeTap() == PushOpening(link: .watchlist, notificationID: "n2"))
    }

    /// Tapped while the app was closed: it waits until the saved sign-in has been checked.
    @Test func aTapAtLaunchWaitsForTheSession() async {
        system.current = .allowed
        store.token = token
        store.account = PushAccount(userID: "u1", since: time.now)
        server["/api/v1/auth/refresh"] = .signedIn("u1")
        server["/api/v1/me"] = .me("u1")
        let session = server.session(savedToken: "r1")
        let push = registration(session)
        time.advance(30)
        push.tapped(PushTap(link: "/u/u9", id: "n1", deliveredAt: time.now))
        #expect(push.takeTap() == nil) // still restoring
        await session.restore()
        await push.sessionChanged()
        #expect(push.takeTap() == PushOpening(link: .profile(userID: "u9"), notificationID: "n1"))
        #expect(store.account == PushAccount(userID: "u1", since: Date(timeIntervalSince1970: 1_000_000)))
    }

    /// With the app in front, a push is shown only for the account the phone is registered for.
    @Test func aPushArrivingForAnotherAccountIsNotShown() async {
        let (session, push) = await signedInWithPush("u1")
        #expect(push.showsArriving(link: nil))
        await session.signOut()
        #expect(!push.showsArriving(link: nil))
        await server.signIn("u2", to: session)
        await push.sessionChanged()
        #expect(!push.showsArriving(link: nil)) // not until its own token is registered
        await push.received(token: tokenBytes)
        #expect(push.showsArriving(link: nil))
    }

    /// A message for the conversation already open is on screen in a moment: the banner would say it twice.
    @Test func aPushForTheThreadOnScreenIsNotShown() async {
        let (_, push) = await signedInWithPush("u1")
        #expect(push.showsArriving(link: "/messages/c1"))
        push.threadOnScreen = "c1"
        #expect(!push.showsArriving(link: "/messages/c1"))
        #expect(!push.showsArriving(link: "/messages/c1?src=push"))
        #expect(push.showsArriving(link: "/messages/c2"))
        #expect(push.showsArriving(link: nil))
        #expect(push.showsArriving(link: "/watchlist"))
        push.threadOnScreen = nil
        #expect(push.showsArriving(link: "/messages/c1"))
    }

    @Test func theBadgeIsZeroSignedOut() async {
        let (session, push) = await signedInWithPush()
        push.showBadge(4)
        #expect(system.badges.last == 4)
        await session.signOut()
        push.showBadge(4)
        #expect(system.badges.last == 0)
    }

    @Test func nothingIsPrinted() async {
        let (_, push) = await signedInWithPush()
        var dumped = ""
        dump(push, to: &dumped)
        #expect(!"\(push) \(dumped)".contains(token))
    }
}

/// Off the main actor, which other tests keep busy.
@Suite struct PushRemovalLimitTests {
    /// Signing out waits no longer than the limit, even for a request that doesn't stop when cancelled.
    @Test func theWaitIsBoundedForReal() async {
        let clock = ContinuousClock()
        let start = clock.now
        await PushRegistration.within(.milliseconds(100)) {
            await withCheckedContinuation { (done: CheckedContinuation<Void, Never>) in
                // Ignores cancellation: only the limit can end the wait.
                DispatchQueue.global().asyncAfter(deadline: .now() + 2) { done.resume() }
            }
        }
        #expect(clock.now - start < .seconds(1))
    }
}

/// `PushDelegate` is in the app target, which has no tests of its own, so this reads its source.
@Suite struct PushDelegateTests {
    /// The `async` form lets Swift call iOS's completion handler off the main thread, where UIKit ends the app
    /// ("Call must be made on main thread"): every tap on a notification crashed.
    @Test func aTapIsAnsweredThroughTheCompletionHandler() throws {
        let file = repository.appending(path: "clients/shared/ProductExitKit/Sources/ProductExitKit/Push/PushDelegate.swift")
        let source = try String(contentsOf: file, encoding: .utf8)
        let start = try #require(source.range(of: "didReceive response: UNNotificationResponse"))
        let signature = source[start.lowerBound...].prefix { $0 != "{" }
        // Exactly this type: with any other, iOS doesn't find the method and a tap goes nowhere.
        #expect(signature.contains("withCompletionHandler completionHandler: @escaping () -> Void"))
        #expect(!signature.contains("async"))
    }
}
