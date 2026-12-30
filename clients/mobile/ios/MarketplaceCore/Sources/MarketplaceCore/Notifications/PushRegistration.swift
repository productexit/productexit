import ProductExitKit

/// What a tapped push opens here, and which notification to mark read (nil when it wasn't theirs).
public struct PushOpening: Equatable, Sendable {
    public let link: AppLink
    public let notificationID: String?
}

/// The marketplace's side of `PushRegistration` (ProductExitKit): it asks after a first offer, NDA signature, bid,
/// message or watch, and links are `AppLink`s.
extension PushRegistration {
    /// The one sentence before iOS's question.
    public nonisolated static let explanation = "Product Exit can tell you when there's news about your offers, bids, NDAs, "
        + "messages and the listings you watch, with a short alert that never shows what anyone wrote."

    /// The conversation open on screen, set by its view while it shows: its new messages appear there.
    public var threadOnScreen: String? {
        get { screen?.id }
        set { screen = newValue.map { id in PushScreen(id: id) { AppLink(path: $0) == .thread(id: id) } } }
    }

    /// Where the tapped push goes, once the saved sign-in has been checked. Home, saying nothing, when it was for
    /// another account or nobody is signed in.
    public func takeTap() -> PushOpening? {
        guard let arrival = takeArrival() else { return nil }
        guard arrival != PushArrival(link: nil, id: nil) else { return PushOpening(link: .home, notificationID: nil) }
        return PushOpening(link: AppLink(path: arrival.link ?? ""), notificationID: arrival.id)
    }
}
