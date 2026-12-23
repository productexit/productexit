import Foundation
import ProductExitKit

// A YouTube channel for sale: the seller's facts about it, what staff checked, and how it changes hands.

extension ListingSections {
    public struct Channel: Hashable, Sendable {
        /// On YouTube itself. Nil while the NDA hides it.
        public let link: Links.Destination?
        public let facts: [Fact]
        public let review: Review?
        /// Reused, licensed or AI-generated content, music rights and past strikes, in the seller's words.
        public let contentNotes: String?
        public let transfer: String

        public struct Fact: Hashable, Sendable, Identifiable {
            public let label: String
            public let value: String
            public var id: String { label }
        }

        /// Staff looked at the seller's exports once: less than the connected revenue other listings can have.
        public struct Review: Hashable, Sendable {
            /// "Revenue reviewed by our team on December 1, 2026".
            public let title: String
            public let explanation = "We checked the revenue exports the seller gave us on that date. "
                + "It isn't a guarantee, and we don't follow the channel's revenue after it. Ask to see current figures before you buy."
        }

        init(_ c: ListingChannel, format: Format) {
            link = c.channelUrl.flatMap { Links.destination("Open the channel on YouTube", $0) }
                .flatMap { WebPage.isAllowed($0.url, hosts: ["youtube.com"]) ? $0 : nil }
            facts = [
                Fact(label: "Niche", value: c.niche),
                Fact(label: "Monetization", value: c.monetized ? "In the YouTube Partner Program" : "Not monetized by YouTube"),
                Fact(label: "Active strikes", value: c.activeStrikes == 0 ? "None" : format.count(c.activeStrikes)),
                Fact(label: "Brand Account", value: c.brandAccount ? "Yes" : "No"),
            ]
            review = c.revenueReviewedAt.map { Review(title: "Revenue reviewed by our team on \(format.longDate($0))") }
            let notes = c.contentNotes?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            contentNotes = notes.isEmpty ? nil : notes
            transfer = (c.brandAccount ? "" : "This channel isn't on a Brand Account yet, so the seller has to move it to one first. ")
                + "The channel changes hands when the seller makes you the primary owner of its Brand Account. "
                + "Google makes a new owner wait 7 days before they can become the primary owner. "
                + "The seller's AdSense account doesn't transfer: you link your own."
        }
    }
}
