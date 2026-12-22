import MarketplaceCore
import ProductExitKit
import SwiftUI

/// A page of the website the app doesn't have, such as a deal room or Studio.
struct ComingPage: Identifiable, Hashable {
    /// On the website, such as `/deals/<id>`.
    let path: String
    /// One sentence saying where it is.
    let message: String
    var id: String { path }

    init(path: String, message: String? = nil) {
        self.path = path
        self.message = PurchasePages.contains(path: path) ? PurchasePages.notice : message ?? Self.message(for: path)
    }

    /// Whether the notice may offer to open the website: not for a page where something is bought.
    var opensWebsite: Bool { !PurchasePages.contains(path: path) }

    static func deal(_ id: String) -> ComingPage { ComingPage(path: "/deals/\(id)") }
    static func studio(productID: String?) -> ComingPage { ComingPage(path: productID.map { "/studio/listings/\($0)" } ?? "/studio") }

    /// Says plainly where each page is. No "yet" or "for now": App Review refuses an app that reads as unfinished.
    private static func message(for path: String) -> String {
        let pages: [(prefix: String, message: String)] = [
            ("/deals", "Agreements, escrow and the handover are done in your deal room on the website. Sign in there with the same account."),
            ("/studio", "Your listings are managed in Studio, on the website. Sign in there with the same account."),
            ("/account/team", "Your team is in your account on the website."),
            ("/account/referrals", "Referrals are in your account on the website."),
            ("/account/data", "Copies of the documents you signed are in your account on the website, under Your data."),
            ("/account", "This part of your account is on the website."),
        ]
        return pages.first { path.hasPrefix($0.prefix) }?.message ?? "This is on the website."
    }
}

extension View {
    /// Says where `page` is on the website, and opens it there in Safari: the website has its own sign-in, which an
    /// in-app browser wouldn't share.
    func comingNotice(_ page: Binding<ComingPage?>) -> some View {
        sheet(item: page) { ComingNotice(page: $0) }
    }

    /// The same, for a page that two places may show: only the one in front (`isHere`) does, as with `.signInSheet`.
    func comingNotice(_ page: Binding<ComingPage?>, isHere: Bool) -> some View {
        sheet(item: Binding(get: { isHere ? page.wrappedValue : nil }, set: { page.wrappedValue = $0 })) { ComingNotice(page: $0) }
    }
}

struct ComingNotice: View {
    let page: ComingPage
    @Environment(\.apiBaseURL) private var site
    @Environment(\.openURL) private var openURL
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    Image(systemName: page.opensWebsite ? "safari" : "info.circle")
                        .font(.title)
                        .foregroundStyle(Color.brand)
                        .accessibilityHidden(true)
                    Text(page.opensWebsite ? "On the website" : "Not in the app").headingStyle().foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                    Text(page.message).font(.peBody).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
                    if page.opensWebsite {
                        Button("Open the website") {
                            if let url = URL(string: page.path, relativeTo: site)?.absoluteURL { openURL(url) }
                            dismiss()
                        }
                        .buttonStyle(.brand)
                        .accessibilityHint("Opens it in Safari")
                        .padding(.top, 8)
                    }
                }
                .padding(24)
                .frame(maxWidth: 480, alignment: .leading)
                .frame(maxWidth: .infinity)
            }
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Not now") { dismiss() } } }
        }
        .presentationDetents([.medium, .large])
    }
}
