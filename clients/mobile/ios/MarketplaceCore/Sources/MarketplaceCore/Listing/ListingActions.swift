import Foundation
import ProductExitKit

// What the visitor can do on a listing, decided by the server's state. Tasks that act add to it.

extension ListingSections {
    // MARK: What the visitor can do

    /// Decided by the server's state alone: the listing's status, the visitor, the NDA and the auction.
    public struct ActionArea: Hashable, Sendable {
        public let nda: NDANotice?
        public let offer: Offer
        /// What a buyer must have before offering or bidding. Empty for the seller.
        public let requirements: [String]
        /// The same, for `RequirementsNotice`. Nil for the seller.
        public let buyerRequirements: ListingBuyerRequirements?
        /// Asking the seller a question. Not for the seller.
        public let canMessage: Bool

        public enum Offer: Hashable, Sendable {
            /// Their deal on this listing is open.
            case yourDeal(dealID: String)
            /// The seller's own listing.
            case yourListing(productID: String?)
            /// Someone else's deal is in progress.
            case underOffer(String)
            /// The auction or listing is over, and it isn't theirs.
            case closed(String)
            /// Bids are open. `standing` says how theirs is doing.
            case bidding(minimum: String, standing: String?)
            /// Their offer, waiting for an answer.
            case pendingOffer(PendingOffer)
            /// Offers are open.
            case offers
        }

        public struct PendingOffer: Hashable, Sendable {
            public let id: String
            public let text: String
            public let awaiting: OfferSide
        }

        init(_ d: ListingDetail, now: Date, format: Format) {
            nda = d.nda.map { NDANotice($0, viewer: d.viewer, sellerName: d.seller.displayName, listingID: d.id, listingStatus: d.status) }
            let isSeller = d.viewer?.isSeller == true
            canMessage = !isSeller
            // In the website's words. The seller is never asked for their own listing's.
            requirements = isSeller ? [] : ListingRequirements(d.buyerRequirements)?.items.map(\.text) ?? []
            buyerRequirements = isSeller ? nil : d.buyerRequirements
            offer = Self.offer(d, now: now, format: format)
        }

        private static func offer(_ d: ListingDetail, now: Date, format: Format) -> Offer {
            if let deal = d.viewer?.dealId { return .yourDeal(dealID: deal) }
            if d.viewer?.isSeller == true { return .yourListing(productID: d.viewer?.productId) }
            if let auction = d.auction {
                // The server decides when bidding ends: past `endsAt` by this phone's clock it may still take bids, after
                // a last-second bid moved the end on. The bidding panel says it's closing and reads the listing again.
                let open = auction.open && d.status == .published
                guard open else {
                    if d.status == .underOffer { return .underOffer("Auction won. A deal is in progress.") }
                    return .closed(auction.viewerStatus == .leading ? "This auction has ended. Your bid was the highest." : "This auction has ended.")
                }
                let standing: String? = switch auction.viewerStatus {
                case .leading: "You're the highest bidder."
                case .outbid: "You've been outbid."
                case .notBidding, .unknown: nil
                }
                return .bidding(minimum: "Minimum bid \(format.money(auction.minNextBidCents))", standing: standing)
            }
            switch d.status {
            case .underOffer:
                return .underOffer(d.underLoi ? "Under LOI. The seller is in exclusive talks." : "Under offer. A deal is in progress.")
            case .ended, .sold, .withdrawn, .removed, .unknown:
                return .closed("This listing isn't taking offers.")
            case .published:
                break
            }
            if let offer = d.viewer?.pendingOffer {
                let amount = format.money(offer.amountCents)
                let text = switch offer.awaiting {
                case .seller: "Your offer of \(amount) is with the seller."
                case .buyer: "The seller replied with \(amount). It's your turn to answer."
                case .unknown: "You have an open offer of \(amount)."
                }
                return .pendingOffer(PendingOffer(id: offer.id, text: text, awaiting: offer.awaiting))
            }
            return .offers
        }
    }

    /// What the NDA keeps from this visitor, in words.
    public struct NDANotice: Hashable, Sendable {
        public let title: String
        public let message: String
        /// What stays hidden, as the website lists them.
        public let hidden: [String]
        public let status: ListingDetail.NDA.Status
        /// They see everything already.
        public let unlocked: Bool
        public let isSeller: Bool
        public let listingID: String
        /// Signing, or signing in to sign (NDA.swift).
        public let action: Action
        /// Their signed copy opens from the card.
        public let showsSignedCopies: Bool

        init(_ nda: ListingDetail.NDA, viewer: ListingDetail.Viewer?, sellerName: String, listingID: String, listingStatus: ListingStatus) {
            self.listingID = listingID
            action = Self.action(nda, viewer: viewer, listingStatus: listingStatus)
            showsSignedCopies = Self.showsSignedCopies(nda, viewer: viewer)
            hidden = nda.hidden.compactMap(Self.label)
            status = nda.status
            unlocked = nda.unlocked
            isSeller = viewer?.isSeller == true
            if isSeller {
                title = "NDA required"
                message = "You see everything. Other visitors don't see these until you approve their signed NDA:"
            } else if nda.unlocked {
                title = "Confidential details"
                message = "You're seeing confidential details covered by the NDA you signed. Keep them to yourself."
            } else {
                title = "Some details are confidential"
                let whose = nda.kind == .custom ? "their" : "an"
                var text = "The seller shares these after you sign \(whose) NDA and they approve your request:"
                switch nda.status {
                case .pending: text += "\n\nYou signed the NDA and we emailed you a copy. \(sellerName) is reviewing your request."
                case .declined: text += "\n\nThe seller decided not to share these details with you."
                case .unsigned, .approved, .unknown: break
                }
                message = text
            }
        }

        static func label(_ section: NDASection) -> String? {
            switch section {
            case .identity: "Product name, logo and links"
            case .seller: "Seller's name and profile"
            case .description: "Description and reason for selling"
            case .financials: "Revenue and costs"
            case .traction: "Traction numbers"
            case .media: "Photos and video"
            case .tech: "Tech stack and infrastructure"
            case .unknown: nil
            }
        }
    }
}
