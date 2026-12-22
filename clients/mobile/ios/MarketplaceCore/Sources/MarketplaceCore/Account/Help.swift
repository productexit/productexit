import Foundation

/// Where to get help. The guides open in the app; the questions and answers on the website.
public enum Help {
    public static let supportEmail = "support@productexit.com"

    public struct Article: Identifiable, Sendable {
        public let title: String
        public let summary: String
        let path: String
        public var id: String { path }

        /// - Parameter site: the website, which is where the API is.
        public func url(on site: URL) -> URL { site.appending(path: path) }

        /// Where the app shows it itself, or nil for the website.
        public var page: PublicPage? { URL(string: "/\(path)").flatMap { PublicPage(link: $0, host: "") } }
    }

    /// As the website lists them.
    public static let articles = [
        Article(
            title: "The deal room, step by step",
            summary: "Deal statuses, filling in and signing agreements, signed copies, the handover checklist and the data room.",
            path: "guides/deal-room"
        ),
        Article(
            title: "Escrow, step by step",
            summary: "What the buyer and seller each do on Escrow.com, who pays which fee, and the inspection period.",
            path: "guides/escrow-steps"
        ),
        Article(
            title: "Disputes", summary: "How to raise an issue, what support can and can’t do, and how an issue ends.",
            path: "guides/disputes"
        ),
        Article(
            title: "Contacting support", summary: "What to include, how fast we reply, and what we will never ask you for.",
            path: "guides/contacting-support"
        ),
        Article(title: "Questions and answers", summary: "Offers, auctions, NDAs, fees and selling.", path: "help"),
        Article(title: "All guides", summary: "Longer reads for buyers and sellers.", path: "guides"),
    ]
}
