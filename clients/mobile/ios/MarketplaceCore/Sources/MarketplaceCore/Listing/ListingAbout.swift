import Foundation
import ProductExitKit

// What is for sale: the seller's words, links, tech and code.

extension ListingSections {
    // MARK: About and links

    public struct About: Hashable, Sendable {
        public let title: String
        public let description: String
        /// The first six sentences, when there are more.
        public let preview: String?
        /// "Read all (2 min)".
        public let readAll: String?
        public let saleReason: String

        init(_ d: ListingDetail) {
            title = d.type == .socialChannel ? "About the channel" : "About the product"
            description = d.description
            preview = Self.preview(d.description, sentences: 6)
            let words = d.description.split(whereSeparator: \.isWhitespace).count
            readAll = preview == nil ? nil : "Read all (\(max(1, Int((Double(words) / 200).rounded()))) min)"
            saleReason = d.saleReason
        }

        /// Cut after `sentences` sentences. Nil when it already fits.
        static func preview(_ text: String, sentences: Int) -> String? {
            var count = 0
            var index = text.startIndex
            while index < text.endIndex {
                let next = text.index(after: index)
                if ".!?".contains(text[index]), next == text.endIndex || (text[next].isWhitespace && !".!?".contains(text[next])) {
                    count += 1
                    if count == sentences {
                        let rest = text[next...].trimmingCharacters(in: .whitespacesAndNewlines)
                        return rest.isEmpty ? nil : String(text[..<next])
                    }
                }
                index = next
            }
            return nil
        }
    }

    public struct Links: Hashable, Sendable {
        public let socials: [Destination]
        public let links: [Destination]

        public struct Destination: Hashable, Sendable, Identifiable {
            public let label: String
            public let url: URL
            /// Shown before leaving the app.
            public let host: String
            public var id: URL { url }
        }

        init?(_ d: ListingDetail) {
            socials = d.socials.compactMap { s in
                let label: String? = switch s.platform {
                case .github: "GitHub"
                case .x: "X"
                case .instagram: "Instagram"
                case .facebook: "Facebook"
                case .tiktok: "TikTok"
                case .youtube: "YouTube"
                case .unknown: nil
                }
                return label.flatMap { Self.destination($0, s.url) }
            }
            links = d.links.compactMap { Self.destination($0.label, $0.url) }
            if socials.isEmpty, links.isEmpty { return nil }
        }

        /// Web pages only, so a seller's link can't open something else on the phone.
        static func destination(_ label: String, _ text: String) -> Destination? {
            guard let url = URL(string: text), let scheme = url.scheme?.lowercased(), scheme == "https" || scheme == "http",
                  let host = url.host(), !host.isEmpty else { return nil }
            return Destination(label: label, url: url, host: host)
        }
    }

    // MARK: Tech

    public struct Tech: Hashable, Sendable {
        /// "3,970 commits · 52% test coverage · code scan passed".
        public let summary: String?
        public let stack: [String]
        /// The three biggest, then "Other".
        public let languages: [Language]
        public let services: [Service]

        public struct Language: Hashable, Sendable, Identifiable {
            public let name: String
            public let share: String
            public let fraction: Double
            public var id: String { name }
        }

        public struct Service: Hashable, Sendable, Identifiable {
            public let layer: String
            public let service: String
            public let transfersAs: String
            public let cost: String
            public var id: String { "\(layer)-\(service)" }
        }

        init?(_ d: ListingDetail, format: Format) {
            let t = d.tech
            let parts = [
                t.commitCount.map { "\(format.count($0)) commits" },
                t.testCoverageBps.map { "\(format.percent($0)) test coverage" },
                t.codeScanPassed ? "code scan passed" : nil,
            ].compactMap { $0 }
            summary = parts.isEmpty ? nil : parts.joined(separator: " · ")
            stack = d.techStack
            languages = Self.languages(t.languages, format: format)
            services = t.services.map {
                Service(
                    layer: $0.layer, service: $0.service, transfersAs: $0.transfersAs,
                    cost: $0.monthlyCostCents.map(format.money) ?? ($0.costNote.isEmpty ? "—" : $0.costNote)
                )
            }
            if languages.isEmpty, services.isEmpty, stack.isEmpty { return nil }
        }

        static func languages(_ all: [ListingDetail.Language], format: Format) -> [Language] {
            var shown = Array(all.prefix(3))
            let other = all.dropFirst(3).reduce(0) { $0 + $1.shareBps }
            if other > 0 { shown.append(ListingDetail.Language(name: "Other", shareBps: other)) }
            return shown.map { Language(name: $0.name, share: format.percent($0.shareBps), fraction: Double($0.shareBps) / 10_000) }
        }
    }

    public struct Code: Hashable, Sendable {
        public let verified: Bool
        public let facts: [Figure]
        /// "Go 67% · TypeScript 33%".
        public let languages: String?
        public let repositories: String?
        public let note = "Read-only statistics. The source code itself is never shared through Product Exit."

        init(_ c: ListingDetail.Tech.Code, format: Format) {
            verified = c.verified
            let age = c.repoAgeMonths < 1 ? "Under a month"
                : c.repoAgeMonths < 24 ? "\(c.repoAgeMonths) \(c.repoAgeMonths == 1 ? "month" : "months")"
                : "\((Double(c.repoAgeMonths) / 12).formatted(.number.precision(.fractionLength(0...1)).locale(format.locale))) years"
            facts = [
                ("Commits, last 30 days", format.count(c.commits30d)),
                ("Commits, last 90 days", format.count(c.commits90d)),
                ("Last commit", c.lastCommitAt.map(format.longDate) ?? "—"),
                ("Contributors", format.count(c.contributors)),
                ("Repository age", age),
                ("Open issues", format.count(c.openIssues)),
                ("Lines of code (approx.)", "~\(format.count(c.approxLines))"),
                ("CI configured", c.ciConfigured ? "Yes" : "No"),
            ].map { Figure(label: $0.0, value: $0.1, selfReported: false) }
            let languages = c.languages.prefix(4).map { "\($0.name) \(format.percent($0.shareBps))" }
            self.languages = languages.isEmpty ? nil : languages.joined(separator: " · ")
            repositories = c.repoNames.isEmpty ? nil : c.repoNames.joined(separator: ", ")
        }
    }
}
