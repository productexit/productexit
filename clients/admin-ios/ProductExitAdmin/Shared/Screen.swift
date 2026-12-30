import AdminCore
import ProductExitKit
import SwiftUI

/// The body of every screen: scrolls, keeps a readable width, and sits on the page colour.
struct ScreenScroll<Content: View>: View {
    @ViewBuilder let content: Content

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) { content }
                .frame(maxWidth: 720)
                .padding(20)
                .frame(maxWidth: .infinity)
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Color.pePage.ignoresSafeArea())
    }
}

extension View {
    /// A pushed screen's title bar.
    func screenTitle(_ title: String) -> some View {
        navigationTitle(title).navigationBarTitleDisplayMode(.inline)
    }
}

/// A screen that loads one thing: loading, errors, two-factor, pull to refresh, and up to date when you come back.
struct LoadedScreen<Value: Sendable, Content: View>: View {
    private let title: String
    private let refreshesOnReturn: Bool
    private let content: (Value, @escaping Reload) -> Content
    private let key: AnyHashable?
    private let load: @Sendable () async throws -> Value
    @Environment(ChangeLog.self) private var changes
    @State private var source: Source
    @State private var loader: Loader<StaffResult<Value>>

    /// The latest `load`: the one this screen was made with doesn't know about a choice made since.
    @MainActor private final class Source {
        var load: @Sendable () async throws -> Value
        init(_ load: @escaping @Sendable () async throws -> Value) { self.load = load }
    }

    /// - Parameters:
    ///   - refreshesOnReturn: false where the server logs every view.
    ///   - key: loads again when it changes, keeping what is on screen until the answer comes.
    init(
        _ title: String, refreshesOnReturn: Bool = true, key: AnyHashable? = nil, load: @escaping @Sendable () async throws -> Value,
        @ViewBuilder content: @escaping (Value, @escaping Reload) -> Content
    ) {
        self.title = title
        self.refreshesOnReturn = refreshesOnReturn
        self.content = content
        self.key = key
        self.load = load
        let source = Source(load)
        _source = State(initialValue: source)
        _loader = State(initialValue: Loader { try await .from(source.load) })
    }

    var body: some View {
        ZStack {
            switch loader.state {
            case .loading:
                ProgressView("Loading").frame(maxWidth: .infinity, maxHeight: .infinity)
            case .failed(let message):
                MessageView(title: "Couldn't load this", message: message, systemImage: "exclamationmark.triangle", retry: loader.load)
            case .loaded(.twoFactorRequired):
                ScreenScroll { TwoFactorCard(retry: loader.load) }
            case .loaded(.allowed(let value)):
                content(value, loader.load)
            }
        }
        .background(Color.pePage.ignoresSafeArea())
        // In its own task: SwiftUI cancels a refresh when the view that started it goes away.
        .refreshable { await Task { await loader.load() }.value }
        .safeAreaInset(edge: .bottom, spacing: 0) {
            if let error = loader.reloadError { ReloadErrorBanner(message: error) }
        }
        .screenTitle(title)
        .onChange(of: key) {
            source.load = load
            Task { await loader.load() }
        }
        .onChange(of: changes.alerts) { if refreshesOnReturn { Task { await loader.load() } } }
        .task { if refreshesOnReturn { await loader.load() } else { await loader.loadIfNeeded() } }
    }
}

/// The server refuses admin routes until the account has two-factor on, which only the website can do.
struct TwoFactorCard: View {
    let retry: Reload

    var body: some View {
        MessageCard(
            title: "Turn on two-factor",
            message: "Staff accounts need two-factor sign-in. Turn it on under Security on the Product Exit website, then try again.",
            systemImage: "lock.shield", retry: retry
        )
    }
}

struct EmptyCard: View {
    let title: String
    var message = "Pull down to check again."
    var systemImage = "checkmark.circle"

    var body: some View { MessageCard(title: title, message: message, systemImage: systemImage) }
}
