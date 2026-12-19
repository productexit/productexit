import MarketplaceCore
import ProductExitKit
import SwiftUI

/// How to reach support, what to read, and the legal documents. Works signed out.
struct HelpView: View {
    @State private var legal: Loader<[LegalSummary]>
    @State private var isCopied = false
    @Environment(\.openURL) private var openURL
    @Environment(\.apiBaseURL) private var site

    init(client: APIClient) {
        _legal = State(initialValue: Loader { try await LegalAPI(client: client).current().filter { $0.kind != .unknown } })
    }

    var body: some View {
        List {
            Section {
                Button(action: email) {
                    Label {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("Email support")
                            Text(Help.supportEmail).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                        }
                    } icon: { Image(systemName: "envelope") }
                }
                Button(isCopied ? "Address copied" : "Copy the address", systemImage: "doc.on.doc", action: copy)
            } header: {
                Text("Contact support")
            } footer: {
                Text("Include your account email and any listing or deal reference. We aim to reply within one business day. We will never ask for your password, a two-factor code or card details.")
                    .font(.peSmall)
            }
            Section {
                ForEach(Help.articles) { article in
                    Link(destination: article.url(on: site)) {
                        HStack {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(article.title).foregroundStyle(Color.peInk)
                                Text(article.summary).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            Image(systemName: "arrow.up.right").foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
                        }
                    }
                    .accessibilityHint("Opens the website")
                }
            } header: {
                Text("Guides")
            } footer: {
                Text("These open on our website.").font(.peSmall)
            }
            Section("Legal") { documents }
        }
        .accountList()
        .navigationTitle("Help")
        .refreshable { await legal.load() }
        .task { await legal.loadIfNeeded() }
    }

    @ViewBuilder
    private var documents: some View {
        switch legal.state {
        case .loading:
            ProgressView("Loading").frame(maxWidth: .infinity)
        case .failed(let message):
            Text(message).foregroundStyle(Color.peTextSecondary)
            Button("Try again") { Task { await legal.load() } }
        case .loaded(let documents):
            if documents.isEmpty { Text("Nothing is published yet.").foregroundStyle(Color.peTextSecondary) }
            ForEach(documents, id: \.kind) { document in
                NavigationLink(document.title, value: AccountPage.legal(document.kind)).foregroundStyle(Color.peInk)
            }
        }
    }

    private func email() {
        openURL(URL(string: "mailto:\(Help.supportEmail)")!) { isOpened in
            if !isOpened { copy() } // there is no mail app
        }
    }

    private func copy() {
        UIPasteboard.general.string = Help.supportEmail
        isCopied = true
        announce("Address copied")
    }
}
