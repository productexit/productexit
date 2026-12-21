import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct RequirementsTests {
    private func refusal(_ code: String, missing: [String] = []) -> APIError {
        .response(.init(status: 403, code: APIErrorCode(rawValue: code), message: "From the server.", missing: missing))
    }

    // MARK: Refusals

    @Test func eachMissingValueOpensWhatFixesIt() throws {
        let identity = try #require(Requirements(error: refusal("BUYER_REQUIREMENTS_NOT_MET", missing: ["identity"])))
        #expect(identity.actions == [.verifyIdentity] && identity.message == "From the server.")
        let proof = try #require(Requirements(error: refusal("BUYER_REQUIREMENTS_NOT_MET", missing: ["proof_of_funds"])))
        #expect(proof.actions == [.addProofOfFunds])
        // The website's order, whatever the server's, and nothing for a value added later.
        let both = try #require(Requirements(error: refusal("BUYER_REQUIREMENTS_NOT_MET", missing: ["plaid", "proof_of_funds", "identity"])))
        #expect(both.actions == [.verifyIdentity, .addProofOfFunds])
        #expect(Requirements(error: refusal("BUYER_REQUIREMENTS_NOT_MET"))?.actions == [])
        #expect(RequirementAction.verifyIdentity.title == "Verify your identity")
        #expect(RequirementAction.addProofOfFunds.title == "Add proof of funds")
    }

    @Test func anIdentityRefusalOpensIdentity() throws {
        let found = try #require(Requirements(error: refusal("IDENTITY_REQUIRED")))
        #expect(found.actions == [.verifyIdentity] && found.message == "From the server." && found.afterwards == "Then try again.")
    }

    @Test func anyOtherErrorIsTheFormsOwn() {
        #expect(Requirements(error: refusal("USER_BLOCKED")) == nil)
        #expect(Requirements(error: refusal("MEMBERSHIP_REQUIRED")) == nil)
        #expect(Requirements(error: APIError.network(URLError(.timedOut))) == nil)
        #expect(Requirements(error: CancellationError()) == nil)
    }

    @Test func readsMissingFromTheServersAnswer() async throws {
        let server = FakeServer()
        let session = await server.signedIn()
        server["/api/v1/listings/l1/offers"] = .json(
            #"{"error":{"code":"BUYER_REQUIREMENTS_NOT_MET","message":"Add proof of funds.","missing":["proof_of_funds"]}}"#, status: 403
        )
        let error = await #expect(throws: APIError.self) { try await session.client.send(.post, "/api/v1/listings/l1/offers") }
        let refused = try #require(error)
        let found = try #require(Requirements(error: refused))
        #expect(found.actions == [.addProofOfFunds] && found.message == "Add proof of funds.")
    }

    // MARK: A listing's notice

    @Test func aTierThisVersionDoesntKnowDecodesSafely() throws {
        let json = Data(#"{"requireIdentity":false,"requireProofOfFunds":true,"proofTier":"10m_plus"}"#.utf8)
        let decoded = try APIJSON.decoder().decode(ListingBuyerRequirements.self, from: json)
        #expect(decoded.proofTier == .unknown)
        #expect(ListingRequirements(decoded)?.items.map(\.text) == ["Proof of funds"])
    }

    @Test func noNoticeWhenTheSellerAsksForNothing() {
        #expect(ListingRequirements(ListingBuyerRequirements(requireIdentity: false, requireProofOfFunds: false)) == nil)
        // Without proof, a tier means nothing.
        #expect(ListingRequirements(ListingBuyerRequirements(requireIdentity: false, requireProofOfFunds: false, proofTier: .over1m)) == nil)
    }

    @Test func theNoticeSaysWhatTheWebsiteSays() throws {
        let both = try #require(ListingRequirements(ListingBuyerRequirements(requireIdentity: true, requireProofOfFunds: true, proofTier: .from50kTo250k)))
        #expect(ListingRequirements.title == "This seller requires buyers to have")
        #expect(both.items.map(\.text) == ["Verified identity", "Proof of funds ($50k–$250k or above)"])
        #expect(both.items.map(\.action) == [.verifyIdentity, .addProofOfFunds])
        let identity = try #require(ListingRequirements(ListingBuyerRequirements(requireIdentity: true, requireProofOfFunds: false)))
        #expect(identity.items.map(\.text) == ["Verified identity"])
        let proof = try #require(ListingRequirements(ListingBuyerRequirements(requireIdentity: false, requireProofOfFunds: true)))
        #expect(proof.items.map(\.text) == ["Proof of funds"])

        // The same words as buyers/requirements.tsx, which links each to the same place.
        let web = try String(contentsOf: repository.appending(path: "clients/web/src/features/buyers/requirements.tsx"), encoding: .utf8)
        let notice = try #require(web.range(of: "export function BuyerRequirementsNotice")).upperBound
        let body = String(web[notice...]).components(separatedBy: "export function").first ?? ""
        #expect(body.contains(">\(ListingRequirements.title)<"))
        let identityItem = try #require(body.range(of: "requirements.requireIdentity && ("))
        let proofItem = try #require(body.range(of: "requirements.requireProofOfFunds && ("))
        let identityPart = body[identityItem.upperBound..<proofItem.lowerBound]
        #expect(identityPart.contains("/profile#profile-identity") && identityPart.contains(">Verified identity<"))
        let proofPart = body[proofItem.upperBound...]
        #expect(proofPart.contains("#proof-of-funds") && proofPart.contains("Proof of funds{tier ? ` (${tier} or above)` : ''}"))
    }

    @Test func tiersAreLabelledAsOnTheWebsite() throws {
        let web = try String(contentsOf: repository.appending(path: "clients/web/src/features/buyers/labels.ts"), encoding: .utf8)
        let tiers: [ProofTier] = [.under50k, .from50kTo250k, .from250kTo1m, .over1m]
        for tier in tiers {
            #expect(web.contains("case '\(tier.rawValue)':\n      return '\(tier.label)'"), "\(tier.rawValue)")
        }
        #expect(ProofTier.unset.label.isEmpty && ProofTier.unknown.label.isEmpty)
        // Every tier in the contract is known here.
        let contract = try String(contentsOf: repository.appending(path: "server/api/openapi.yaml"), encoding: .utf8)
        #expect(contract.contains(#"enum: ["", \#(tiers.map(\.rawValue).joined(separator: ", "))]"#))
    }
}
