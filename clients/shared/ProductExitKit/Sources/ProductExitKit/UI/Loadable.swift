import Observation
import SwiftUI

public enum Loadable<Value> {
    case loading
    case failed(message: String)
    case loaded(Value)

    public var value: Value? {
        if case .loaded(let value) = self { value } else { nil }
    }
}

extension Loadable: Sendable where Value: Sendable {}
extension Loadable: Equatable where Value: Equatable {}

/// Loads one thing for a screen. Reloading keeps what's on screen; the newest load wins.
///
/// Start it from `.task { await loader.loadIfNeeded() }` and reload from `.refreshable { await loader.load() }`.
/// Make a new one when a different person signs in.
@MainActor
@Observable
public final class Loader<Value: Sendable> {
    public private(set) var state = Loadable<Value>.loading
    /// Why a reload failed while older content stays on screen.
    public private(set) var reloadError: String?

    @ObservationIgnored private let fetch: @MainActor () async throws -> Value
    @ObservationIgnored private var latest = 0

    public init(_ fetch: @escaping @MainActor () async throws -> Value) { self.fetch = fetch }

    /// Loads unless there is already something to show.
    public func loadIfNeeded() async {
        if state.value == nil { await load() }
    }

    public func load() async {
        latest += 1
        let mine = latest
        if state.value == nil { state = .loading }
        do {
            // Its own task, because changing `state` can remove the view whose refresh or
            // `.task` called this; SwiftUI would then cancel the fetch and leave the spinner up.
            let value = try await Task { try await fetch() }.value
            guard mine == latest else { return }
            reloadError = nil
            state = .loaded(value)
        } catch is CancellationError {
            // The screen went away. Its next appearance loads again.
        } catch {
            guard mine == latest else { return }
            if state.value == nil {
                state = .failed(message: error.userMessage)
            } else {
                reloadError = error.userMessage
            }
        }
    }
}

/// Text for when there is nothing to show.
public struct EmptyMessage: Sendable {
    let title: String
    let message: String
    let systemImage: String

    public init(title: String, message: String, systemImage: String = "tray") {
        self.title = title
        self.message = message
        self.systemImage = systemImage
    }
}

/// Loading, error with a retry, empty, or content. Every state but loading works with `.refreshable`.
public struct LoadableView<Value, Content: View>: View {
    private let state: Loadable<Value>
    private let empty: EmptyMessage?
    private let isEmpty: (Value) -> Bool
    private let retry: @MainActor () async -> Void
    private let content: (Value) -> Content

    /// - Parameters:
    ///   - empty: shown instead of `content` when `isEmpty` is true.
    ///   - content: should scroll (a `List`, for example) for pull to refresh to work.
    public init(
        _ state: Loadable<Value>, empty: EmptyMessage? = nil, isEmpty: @escaping (Value) -> Bool = { _ in false },
        retry: @escaping @MainActor () async -> Void, @ViewBuilder content: @escaping (Value) -> Content
    ) {
        self.state = state
        self.empty = empty
        self.isEmpty = isEmpty
        self.retry = retry
        self.content = content
    }

    public var body: some View {
        switch state {
        case .loading:
            ProgressView("Loading")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .failed(let message):
            MessageView(title: "Couldn't load this", message: message, systemImage: "exclamationmark.triangle", retry: retry)
        case .loaded(let value):
            if let empty, isEmpty(value) {
                MessageView(title: empty.title, message: empty.message, systemImage: empty.systemImage)
            } else {
                content(value)
            }
        }
    }
}

extension LoadableView where Value: Collection {
    /// For lists: empty when the collection is.
    public init(
        list state: Loadable<Value>, empty: EmptyMessage,
        retry: @escaping @MainActor () async -> Void, @ViewBuilder content: @escaping (Value) -> Content
    ) {
        self.init(state, empty: empty, isEmpty: \.isEmpty, retry: retry, content: content)
    }
}

/// A full-screen message, with an optional retry. Also for the offline launch screen and "not built yet" tabs.
public struct MessageView: View {
    private let title: String
    private let message: String
    private let systemImage: String
    private let retry: (@MainActor () async -> Void)?

    public init(title: String, message: String, systemImage: String, retry: (@MainActor () async -> Void)? = nil) {
        self.title = title
        self.message = message
        self.systemImage = systemImage
        self.retry = retry
    }

    public var body: some View {
        // Scrolls so large text fits and pull to refresh works.
        ScrollView {
            MessageCard(title: title, message: message, systemImage: systemImage, retry: retry)
                .frame(maxWidth: 560)
                .padding(20)
                .frame(maxWidth: .infinity)
        }
        .background(Color.pePage.ignoresSafeArea())
    }
}

/// The message on its own, for inside a screen that already scrolls.
public struct MessageCard: View {
    private let title: String
    private let message: String
    private let systemImage: String
    private let actionTitle: String
    private let action: (@MainActor () async -> Void)?

    public init(
        title: String, message: String, systemImage: String, actionTitle: String = "Try again",
        retry action: (@MainActor () async -> Void)? = nil
    ) {
        self.title = title
        self.message = message
        self.systemImage = systemImage
        self.actionTitle = actionTitle
        self.action = action
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Image(systemName: systemImage)
                .font(.title2)
                .foregroundStyle(Color.brand)
                .padding(.bottom, 8)
                .accessibilityHidden(true)
            Text(title).headingStyle().foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
            Text(message).font(.peBody).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
            if let action {
                Button(actionTitle) { Task { await action() } }
                    .buttonStyle(.brand(.ink))
                    .padding(.top, 16)
            }
        }
        .padding(28)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.peSurface, in: .rect(cornerRadius: 16))
        .overlay {
            RoundedRectangle(cornerRadius: 16)
                .strokeBorder(Color.peBorderStrong, style: StrokeStyle(lineWidth: 1, dash: [5, 4]))
        }
    }
}
