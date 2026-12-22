import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/invitations"

private func invitation(_ id: String, reason: String? = nil) -> String {
    let declined = reason.map { #""declinedAt":"2026-12-20T10:00:00Z","declineReason":"\#($0)""# } ?? #""declinedAt":null,"declineReason":null"#
    return #"{"id":"\#(id)","createdAt":"2026-12-19T11:24:48.938114-07:00",\#(declined),"listing":\#(summaryJSON(listingA))}"#
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct InvitationsTests {
    private let server = FakeServer()

    @Test func reasonsInTheWebsitesWords() {
        #expect(DeclineReason.choices.map(\.rawValue) == ["price", "category", "revenue", "tech", "not_buying", "other"])
        #expect(DeclineReason.choices.map(\.label) == [
            "The price doesn’t work", "Not a market I buy in", "Revenue doesn’t fit", "The technology doesn’t fit",
            "I’m not buying right now", "Another reason",
        ])
    }

    @Test func decliningSendsTheReasonAndTheCardSaysSo() async throws {
        let invitations = Invitations(session: await server.signedIn())
        server[path] = Self.invitations(invitation("i1"), invitation("i2", reason: "tech"), invitation("i3", reason: "teleport"))
        await invitations.load()
        let list = try #require(invitations.state.value)
        #expect(list.map(\.declinedText) == [nil, "Not interested: the technology doesn’t fit.", "Not interested: another reason."])
        #expect(list.first?.listing.id == listingA)

        server["\(path)/i1/decline"] = HTTPResponse(status: 204)
        #expect(await invitations.decline(list[0], reason: .notBuying))
        #expect(server.bodies(to: "\(path)/i1/decline").map { $0 as? [String: String] } == [["reason": "not_buying"]])
        #expect(invitations.state.value?.first?.declinedText == "Not interested: I’m not buying right now.")
        #expect(invitations.working.isEmpty)
        // Already declined: nothing more is sent.
        #expect(await !invitations.decline(try #require(invitations.state.value?.first), reason: .other))
        #expect(server.requests(to: "\(path)/i1/decline").count == 1)
    }

    @Test func aRefusalStaysOnTheCard() async throws {
        let invitations = Invitations(session: await server.signedIn())
        server[path] = Self.invitations(invitation("i1"))
        await invitations.load()
        server["\(path)/i1/decline"] = .error(404, "NOT_FOUND", "Invitation not found.")
        #expect(await !invitations.decline(try #require(invitations.state.value?.first), reason: .price))
        #expect(invitations.problems["i1"] == "Invitation not found." && invitations.state.value?.first?.isDeclined == false)
    }

    @Test func aFailedLoadSaysWhy() async {
        let invitations = Invitations(session: await server.signedIn())
        server[path] = .error(500, "INTERNAL", "Try again later.")
        await invitations.load()
        #expect(invitations.state == .failed(message: "Try again later."))
    }

    private static func invitations(_ rows: String...) -> HTTPResponse {
        .json(#"{"invitations":[\#(rows.joined(separator: ","))]}"#)
    }
}
