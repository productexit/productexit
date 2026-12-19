import Foundation
import ProductExitKit

/// An entry in a deal room's log.
public struct DealActivity: Decodable, Equatable, Identifiable, Sendable {
    public enum Kind: String, ServerEnum { case message, event, unknown }

    public let id: String
    public let type: Kind
    let kind: String
    public let actorName: String?
    let body: String
    let data: [String: JSONValue]
    public let createdAt: Date

    public var author: String { type == .message ? actorName ?? "Someone" : "System" }

    /// What happened, in the web's words. People's messages are their own.
    public func text(currency: String, supportDays: Int) -> String {
        if kind == "message" || kind == "support" { return body }
        let sentence = event(currency: currency, supportDays: supportDays)
        return sentence.hasSuffix(".") ? sentence : sentence + "."
    }

    private func event(currency: String, supportDays: Int) -> String {
        let actor = actorName ?? "Someone"
        let title = data["title"]?.string ?? "an item"
        let amount = data["amountCents"]?.int.map { Money(cents: Int64($0), currency: currency).formatted(trimZeroFraction: true) }
        func tail(_ key: String) -> String { data[key]?.string.flatMap { $0.isEmpty ? nil : ": \($0)" } ?? "" }

        switch kind {
        case "deal_opened": return amount.map { "Offer of \($0) accepted by \(actor)" } ?? "Offer accepted by \(actor)"
        case "auction_won": return amount.map { "Auction won by \(actor) with a bid of \($0)" } ?? "Auction won by \(actor)"
        case "agreement_signed":
            let name = data["agreement"]?.string.flatMap { AgreementKind(rawValue: $0) }.flatMap { $0 == .unknown ? nil : $0 }
            return "\(actor) signed \(name.map { "the \($0.label(supportDays: supportDays))" } ?? "an agreement")"
        case "agreements_complete": return "All agreements are signed by both parties. Escrow funding is next"
        case "funded": return amount.map { "\($0) received into escrow" } ?? "Escrow funded"
        case "item_sent": return "\(actor) sent \(title)"
        case "item_unsent": return "\(actor) retracted \(title)"
        case "item_confirmed": return "\(title) transfer confirmed by \(actor)"
        case "item_unconfirmed": return "\(actor) reopened \(title)"
        case "repo_transfer_verified": return "\(title) transfer verified through GitHub for \(actor)"
        case "inspection_started": return "Every asset is confirmed. The \(data["days"]?.int.map { "\($0)-day " } ?? "")inspection window has started"
        case "issue_raised": return "\(actor) raised an issue. The deal is paused until Product Exit support resolves it"
        case "escrow_started": return "\(actor) opened the escrow transaction on Escrow.com"
        case "escrow_cancelled": return "The Escrow.com transaction was cancelled before it was paid"
        case "escrow_released": return "Escrow.com released \(amount ?? "the funds") to the seller. The deal is complete"
        case "escrow_refunded": return amount.map { "Escrow.com refunded \($0) to the buyer" } ?? "Escrow.com refunded the buyer"
        case "dispute_resolved":
            if let ended = data["dealEnded"]?.string, !ended.isEmpty {
                return "Product Exit support closed the issue, because the deal had already ended" + tail("note")
            }
            let what = switch data["outcome"]?.string {
            case "resume": "resumed the deal"
            case "cancel": "cancelled the deal"
            default: "referred the dispute to Escrow.com. The deal stays paused until it releases or refunds the payment"
            }
            return "Product Exit support \(what)" + tail("note")
        case "loi_edited": return "\(actor) updated the letter of intent"
        case "loi_signed": return "\(actor) signed the letter of intent"
        case "loi_executed": return "Both parties signed the letter of intent. Due diligence has started"
        case "exclusivity_proposed": return "\(actor) proposed extending exclusivity"
        case "exclusivity_extended": return "Both parties extended exclusivity"
        case "exclusivity_reminder": return "Exclusivity is ending. Both parties were reminded"
        case "proceed_requested": return "The buyer asked to proceed to the purchase agreement"
        case "proceed_confirmed": return "The seller confirmed. The purchase agreements are ready"
        case "deal_walked_away": return "\(actor) ended the deal"
        case "cancelled_by_staff": return "Product Exit support removed the listing and cancelled the deal" + tail("reason")
        case "agreements_reissued":
            return "Some signatures were made before the agreement had any text, so they were removed. Please sign again"
        case "agreements_updated":
            return "Product Exit updated the wording of agreements nobody had signed. Read them again before you sign"
        case "agreement_field_set":
            let label = (data["label"]?.string ?? "a detail").lowercased()
            return "\(actor) \(data["cleared"]?.bool == true ? "cleared" : "filled in") \(label)"
        default:
            let words = kind.replacingOccurrences(of: "_", with: " ")
            return words.prefix(1).uppercased() + words.dropFirst()
        }
    }
}

public enum AgreementKind: String, ServerEnum {
    case loi, unknown
    case assetPurchase = "asset_purchase", ipAssignment = "ip_assignment", transitionServices = "transition_services"
    case nonCompeteSupport = "non_compete_support", sharePurchase = "share_purchase"

    public func label(supportDays: Int) -> String {
        switch self {
        case .assetPurchase: "Asset purchase agreement"
        case .ipAssignment: "IP assignment"
        case .transitionServices: supportDays > 0 ? "Transition services (\(supportDays) days)" : "Transition services"
        case .nonCompeteSupport: "Non-compete and post-sale support"
        case .loi: "Letter of intent"
        case .sharePurchase: "Share purchase agreement"
        case .unknown: "Agreement"
        }
    }
}

public enum DealStatus {
    /// A deal's status as people read it. One this app doesn't know shows as written.
    public static func label(_ status: String) -> String {
        switch status {
        case "loi": "Letter of intent"
        case "disputed": "Issue open"
        default: status.prefix(1).uppercased() + status.dropFirst().replacingOccurrences(of: "_", with: " ")
        }
    }

    static func hasEnded(_ status: String) -> Bool { ["completed", "refunded", "cancelled"].contains(status) }
}
