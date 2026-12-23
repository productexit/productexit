import MarketplaceCore
import ProductExitKit
import SwiftUI

// What is for sale: the seller's words, their links, what's included, and how it's built.

struct AboutSection: View {
    let about: ListingSections.About
    @State private var isExpanded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(about.title)
            if !about.description.isEmpty {
                Text(isExpanded ? about.description : about.preview ?? about.description)
                    .font(.pe(17))
                    .lineSpacing(4)
                    .foregroundStyle(Color.peInk)
                    .fixedSize(horizontal: false, vertical: true)
                if let readAll = about.readAll {
                    LinkButton(isExpanded ? "Show less" : readAll) { withAnimation { isExpanded.toggle() } }
                        .accessibilityValue(isExpanded ? "Expanded" : "Collapsed")
                }
            }
            if !about.saleReason.isEmpty {
                Text("Why the seller is selling")
                    .font(.pe(17, .semibold))
                    .foregroundStyle(Color.peInk)
                    .accessibilityAddTraits(.isHeader)
                    .padding(.top, 6)
                Text(about.saleReason).font(.pe(17)).lineSpacing(4).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}

/// The seller's own links. They go to sites Product Exit doesn't control, so the app says so before leaving.
struct LinksSection: View {
    let links: ListingSections.Links
    @State private var leaving: ListingSections.Links.Destination?

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle("Links")
            if !links.socials.isEmpty { chips(links.socials, title: "Socials") }
            if !links.links.isEmpty { chips(links.links, title: links.socials.isEmpty ? nil : "More") }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
        .asksBeforeOpening($leaving)
    }

    private func chips(_ destinations: [ListingSections.Links.Destination], title: String?) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            if let title {
                Text(title).font(.pe(14, .semibold, relativeTo: .subheadline)).foregroundStyle(Color.peTextMuted).accessibilityAddTraits(.isHeader)
            }
            FlowLayout(spacing: 8) {
                ForEach(destinations) { destination in
                    Button { leaving = destination } label: {
                        Label(destination.label, systemImage: "arrow.up.right")
                            .font(.pe(15, .medium))
                            .foregroundStyle(Color.peInk)
                            .padding(.horizontal, 14)
                            .frame(minHeight: 44)
                            .overlay { Capsule().strokeBorder(Color.peBorder) }
                            .contentShape(.capsule)
                    }
                    .buttonStyle(.plain)
                    .accessibilityHint("Opens \(destination.host) in Safari, after asking")
                }
            }
        }
    }
}

extension View {
    /// Says that a seller's link leaves Product Exit, and opens it only if they still want to.
    func asksBeforeOpening(_ leaving: Binding<ListingSections.Links.Destination?>) -> some View {
        modifier(LeavingDialog(leaving: leaving))
    }
}

private struct LeavingDialog: ViewModifier {
    @Binding var leaving: ListingSections.Links.Destination?
    @Environment(\.openURL) private var openURL

    func body(content: Content) -> some View {
        content.confirmationDialog(
            "You're leaving Product Exit", isPresented: Binding { leaving != nil } set: { if !$0 { leaving = nil } },
            titleVisibility: .visible, presenting: leaving
        ) { destination in
            Button("Open \(destination.host)") { openURL(destination.url) }
            Button("Stay here", role: .cancel) {}
        } message: { destination in
            Text("This link is added by the seller and goes to a site we don't control. Only continue if you trust it.\n\n\(destination.url.absoluteString)")
        }
    }
}

struct InclusionsSection: View {
    let items: [String]

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle("What's included in the sale")
            ForEach(Array(items.enumerated()), id: \.offset) { _, item in
                Label {
                    Text(item).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
                } icon: {
                    Image(systemName: "checkmark").foregroundStyle(Color.brand).accessibilityHidden(true)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}

struct TechSection: View {
    let tech: ListingSections.Tech
    /// The web's language colours, checked for contrast there.
    private static let colors: [Color] = [
        Color(red: 0x5B / 255, green: 0x2F / 255, blue: 0xE0 / 255), Color(red: 0xEA / 255, green: 0x58 / 255, blue: 0x0C / 255),
        Color(red: 0x08 / 255, green: 0x91 / 255, blue: 0xB2 / 255), Color(red: 0xCA / 255, green: 0x8A / 255, blue: 0x04 / 255),
    ]

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            SectionTitle("Tech & infrastructure")
            if let summary = tech.summary {
                Text(summary).font(.peMono(14, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary)
            }
            if !tech.stack.isEmpty { TechTags(names: tech.stack) }
            if !tech.languages.isEmpty { languages }
            ForEach(Array(tech.services.enumerated()), id: \.element.id) { index, service in
                if index > 0 { Hairline() }
                VStack(alignment: .leading, spacing: 4) {
                    AdaptiveRow {
                        Text(service.layer).font(.peSmall).foregroundStyle(Color.peTextMuted)
                        Spacer(minLength: 8)
                        Text(service.cost).font(.peMono(15)).foregroundStyle(Color.peInk)
                            .accessibilityLabel("Monthly cost \(service.cost == "—" ? "not given" : service.cost)")
                    }
                    Text(service.service).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                    Text("Transfers as: \(service.transfersAs)").font(.peSmall).foregroundStyle(Color.peTextSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .accessibilityElement(children: .combine)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }

    private var languages: some View {
        VStack(alignment: .leading, spacing: 10) {
            GeometryReader { space in
                HStack(spacing: 2) {
                    ForEach(Array(tech.languages.enumerated()), id: \.element.id) { index, language in
                        Self.colors[index % Self.colors.count].frame(width: max(2, (space.size.width - 6) * language.fraction))
                    }
                }
            }
            .frame(height: 10)
            .clipShape(.capsule)
            .accessibilityHidden(true)
            FlowLayout(spacing: 14) {
                ForEach(Array(tech.languages.enumerated()), id: \.element.id) { index, language in
                    HStack(spacing: 6) {
                        RoundedRectangle(cornerRadius: 2).fill(Self.colors[index % Self.colors.count]).frame(width: 10, height: 10)
                            .accessibilityHidden(true)
                        Text("\(language.name) \(language.share)").font(.peSmall).foregroundStyle(Color.peTextSecondary)
                    }
                }
            }
            .accessibilityElement(children: .combine)
            .accessibilityLabel("Languages: \(tech.languages.map { "\($0.name) \($0.share)" }.joined(separator: ", "))")
        }
    }
}

struct CodeSection: View {
    let code: ListingSections.Code
    @ScaledMetric private var columnWidth = 150.0

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .firstTextBaseline) {
                SectionTitle("Code")
                Spacer(minLength: 8)
                if code.verified { Badge("Verified via GitHub", tone: .brand) }
            }
            LazyVGrid(columns: [GridItem(.adaptive(minimum: columnWidth), alignment: .topLeading)], alignment: .leading, spacing: 14) {
                ForEach(code.facts) { fact in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(fact.label).font(.peSmall).foregroundStyle(Color.peTextMuted).fixedSize(horizontal: false, vertical: true)
                        Text(fact.value).font(.peMono(17)).foregroundStyle(Color.peInk)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityElement(children: .combine)
                }
            }
            if let languages = code.languages { Text(languages).font(.peSmall).foregroundStyle(Color.peTextSecondary) }
            if let repositories = code.repositories {
                Text(repositories).font(.peMono(13, relativeTo: .footnote)).foregroundStyle(Color.peTextSecondary)
                    .accessibilityLabel("Repositories: \(repositories)")
            }
            Text(code.note).font(.peSmall).foregroundStyle(Color.peTextMuted).fixedSize(horizontal: false, vertical: true)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}
