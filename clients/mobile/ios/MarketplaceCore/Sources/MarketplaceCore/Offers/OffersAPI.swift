import Foundation
import ProductExitKit

/// Making, countering and answering offers, and the buyer's own list of them. Every one needs an account.
@MainActor
public final class OffersAPI {
    private let client: APIClient
    private var fees: FeeTerms?

    public init(client: APIClient) { self.client = client }

    /// `POST /listings/{id}/offers`.
    public func make(listingID: String, _ request: MakeOfferRequest) async throws -> OfferRef {
        let answer: OfferEnvelope = try await client.post("/api/v1/listings/\(ListingRoute(id: listingID).ref)/offers", body: request)
        return answer.offer
    }

    /// `POST /offers/{id}/withdraw`: the buyer ends the negotiation.
    public func withdraw(offerID: String) async throws {
        try await client.send(.post, "/api/v1/offers/\(Self.path(offerID))/withdraw")
    }

    /// `POST /offers/{id}/accept`. A buyer accepting a seller's counter signs nothing here: the seller signs in the
    /// deal room. - Returns: the deal that opened.
    public func accept(offerID: String) async throws -> String {
        let answer: AcceptAnswer = try await client.post("/api/v1/offers/\(Self.path(offerID))/accept", body: Empty())
        return answer.dealId
    }

    /// `POST /offers/{id}/decline`: the buyer declines the seller's counter, which ends the negotiation.
    public func decline(offerID: String) async throws {
        try await client.send(.post, "/api/v1/offers/\(Self.path(offerID))/decline")
    }

    /// `POST /offers/{id}/counter`.
    public func counter(offerID: String, _ request: CounterRequest) async throws -> OfferRef {
        let answer: OfferEnvelope = try await client.post("/api/v1/offers/\(Self.path(offerID))/counter", body: request)
        return answer.offer
    }

    /// `GET /me/offers`: the latest proposal of each negotiation, with its history.
    public func myOffers() async throws -> [OfferThread] {
        let list: OfferList = try await client.get("/api/v1/me/offers")
        return list.offers
    }

    /// The platform's success fee and who pays Escrow.com, from `GET /settings`. Asked once.
    public func feeTerms() async throws -> FeeTerms {
        if let fees { return fees }
        let terms: FeeTerms = try await client.get("/api/v1/settings")
        fees = terms
        return terms
    }

    /// An id the server sent, safe in a path.
    private static func path(_ id: String) -> String {
        id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed.subtracting(CharacterSet(charactersIn: "/"))) ?? id
    }

    private struct OfferEnvelope: Decodable { let offer: OfferRef }
    private struct AcceptAnswer: Decodable { let dealId: String }
    private struct Empty: Encodable, Sendable {}
}

/// The API's `MakeOfferRequest`, with only what the website sends.
public struct MakeOfferRequest: Encodable, Equatable, Sendable {
    public let amountCents: Int64
    public let message: String
    /// Always the listing's.
    public let currency: String
    /// Only a share sale is named: an asset sale is the default.
    public let saleType: SaleType?
}

/// The API's `CounterRequest`. A term left out keeps the listing's own.
public struct CounterRequest: Encodable, Equatable, Sendable {
    public let amountCents: Int64
    public let inspectionDays: Int?
    public let supportDays: Int?
    public let message: String
    public let termsNote: String
    public let expiresInDays: Int?
}
