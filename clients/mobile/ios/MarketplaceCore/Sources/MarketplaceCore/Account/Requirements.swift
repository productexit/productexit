import Foundation
import ProductExitKit

/// How much a buyer has shown they can pay, in US dollars. Sellers see the tier, never an amount.
public enum ProofTier: String, ServerEnum {
    /// No verified tier is current, or the listing asks for none.
    case unset = ""
    case under50k = "under_50k", from50kTo250k = "50k_250k", from250kTo1m = "250k_1m", over1m = "1m_plus"
    case unknown

    /// As the website writes it. Empty for `unset`, and for a tier this version doesn't know.
    public var label: String {
        switch self {
        case .under50k: "Under $50k"
        case .from50kTo250k: "$50k–$250k"
        case .from250kTo1m: "$250k–$1m"
        case .over1m: "$1m+"
        case .unset, .unknown: ""
        }
    }
}

/// Something a buyer can do to meet what a seller asks for.
public enum RequirementAction: String, CaseIterable, Identifiable, Hashable, Sendable {
    /// Opens Identity, in Account.
    case verifyIdentity
    /// Opens Proof of funds, under Buyer profile.
    case addProofOfFunds

    public var id: String { rawValue }

    /// The button that opens it, after a refusal.
    public var title: String {
        switch self {
        case .verifyIdentity: "Verify your identity"
        case .addProofOfFunds: "Add proof of funds"
        }
    }
}

/// Why the server refused an NDA, an offer or a bid, and what would fix it. Only for `BUYER_REQUIREMENTS_NOT_MET` and
/// `IDENTITY_REQUIRED`: any other error is the form's own to show.
public struct Requirements: Equatable, Sendable {
    /// The server's own words.
    public let message: String
    /// In the website's order. Empty when the server named nothing this version knows.
    public let actions: [RequirementAction]
    /// Said after the actions.
    public let afterwards: String?

    public init?(error: any Error) {
        guard let error = error as? APIError, let code = error.code else { return nil }
        switch code {
        case "IDENTITY_REQUIRED":
            message = error.message
            actions = [.verifyIdentity]
            afterwards = "Then try again."
        case "BUYER_REQUIREMENTS_NOT_MET":
            message = error.message
            // A value added later is left out, never guessed at.
            actions = RequirementAction.allCases.filter { action in
                error.missing.contains(action == .verifyIdentity ? "identity" : "proof_of_funds")
            }
            afterwards = nil
        default:
            return nil
        }
    }
}

/// The API's `ListingBuyerRequirements`: what a listing's seller asks of buyers before an NDA, an offer or a bid. The
/// listing page passes its `buyerRequirements`.
public struct ListingBuyerRequirements: Decodable, Hashable, Sendable {
    public let requireIdentity: Bool
    public let requireProofOfFunds: Bool
    /// The lowest tier that covers the asking price, when proof is required.
    public let proofTier: ProofTier

    public init(requireIdentity: Bool, requireProofOfFunds: Bool, proofTier: ProofTier = .unset) {
        self.requireIdentity = requireIdentity
        self.requireProofOfFunds = requireProofOfFunds
        self.proofTier = proofTier
    }
}

/// What a listing's notice says, as the website's `BuyerRequirementsNotice` does. Nil when the seller asks for nothing.
/// It says what the seller asks, not whether this buyer has it: the server decides that when they act.
public struct ListingRequirements: Equatable, Sendable {
    public struct Item: Equatable, Sendable, Identifiable {
        public let text: String
        public let action: RequirementAction
        public var id: RequirementAction { action }
    }

    public static let title = "This seller requires buyers to have"

    public let items: [Item]

    public init?(_ requirements: ListingBuyerRequirements) {
        var items: [Item] = []
        if requirements.requireIdentity { items.append(Item(text: "Verified identity", action: .verifyIdentity)) }
        if requirements.requireProofOfFunds {
            let tier = requirements.proofTier.label
            items.append(Item(text: tier.isEmpty ? "Proof of funds" : "Proof of funds (\(tier) or above)", action: .addProofOfFunds))
        }
        guard !items.isEmpty else { return nil }
        self.items = items
    }
}
