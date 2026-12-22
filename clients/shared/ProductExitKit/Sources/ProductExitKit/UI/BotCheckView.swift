import SwiftUI
#if os(iOS)
import WebKit
#endif

/// Where a form's bot check has got to. Make one per form, `load` it when the form appears, show it with `BotCheckView`,
/// and send `token` when `allowsSubmit()`. Then `reset()`: a token works once.
@MainActor
@Observable
public final class BotCheck {
    enum State: Equatable {
        case loading
        /// The server has no bot check.
        case off
        case on(siteKey: String)
        /// Couldn't find out whether there is one.
        case unavailable
    }

    private(set) var state = State.loading
    /// Nil until the check is passed, and always when the server has none.
    public private(set) var token: String?
    /// Something to tell the person.
    public private(set) var problem: String?
    /// The widget couldn't load or run.
    private(set) var hasFailed = false
    /// Changes when the widget must start again.
    private(set) var round = 0

    public init() {}

    /// Finds out whether the server has a bot check.
    public func load(from client: APIClient) async {
        if case .on = state { return }
        state = .loading
        problem = nil
        do {
            state = try await Turnstile.siteKey(from: client).map { .on(siteKey: $0) } ?? .off
        } catch is CancellationError {
        } catch {
            state = .unavailable
            problem = error.userMessage
        }
    }

    /// Whether to send the form now. Says why in `problem` when not.
    public func allowsSubmit() -> Bool {
        switch state {
        case .off: break
        case .on where token != nil: break
        case .on where hasFailed: problem = "The bot check couldn't load. Try it again."; return false
        case .on: problem = "Complete the bot check, then try again."; return false
        case .loading: problem = "The bot check is still loading. Try again in a moment."; return false
        case .unavailable: problem = "The bot check couldn't load. Try it again."; return false
        }
        problem = nil
        return true
    }

    func handle(_ event: Turnstile.Event) {
        switch event {
        case .token(let token):
            self.token = token
            hasFailed = false
            problem = nil
        case .expired:
            token = nil // the widget makes another by itself
        case .failed:
            token = nil
            hasFailed = true
            problem = "The bot check couldn't load. Try it again."
        }
    }

    /// A new widget, for a new token.
    public func reset() {
        token = nil
        hasFailed = false
        problem = nil
        round += 1
    }
}

/// Shows the bot check, or nothing when the server has none.
public struct BotCheckView: View {
    private let check: BotCheck
    private let client: APIClient
    private let action: BotCheckAction

    public init(check: BotCheck, client: APIClient, action: BotCheckAction) {
        self.check = check
        self.client = client
        self.action = action
    }

    public var body: some View {
        switch check.state {
        case .off:
            EmptyView()
        case .loading:
            ProgressView("Loading the bot check")
        case .unavailable:
            retry { Task { await check.load(from: client) } }
        case .on(let siteKey):
            #if os(iOS)
            TurnstileWebView(siteKey: siteKey, action: action, origin: client.baseURL, onEvent: check.handle)
                .frame(height: 72) // the widget is 65
                .id(check.round)
            #endif
            if check.hasFailed { retry(check.reset) }
        }
    }

    private func retry(_ action: @escaping () -> Void) -> some View {
        LinkButton("Try the bot check again", action: action)
    }
}

#if os(iOS)
private struct TurnstileWebView: UIViewRepresentable {
    let siteKey: String
    let action: BotCheckAction
    let origin: URL
    let onEvent: @MainActor (Turnstile.Event) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(onEvent: onEvent) }

    func makeUIView(context: Context) -> WKWebView {
        let configuration = WKWebViewConfiguration()
        configuration.userContentController.add(context.coordinator, name: Turnstile.handlerName)
        let view = WKWebView(frame: .zero, configuration: configuration)
        view.navigationDelegate = context.coordinator
        view.uiDelegate = context.coordinator
        view.scrollView.isScrollEnabled = false
        view.loadHTMLString(Turnstile.html(siteKey: siteKey, action: action), baseURL: origin)
        return view
    }

    func updateUIView(_ view: WKWebView, context: Context) {}

    static func dismantleUIView(_ view: WKWebView, coordinator: Coordinator) {
        view.stopLoading()
        view.configuration.userContentController.removeScriptMessageHandler(forName: Turnstile.handlerName)
    }

    final class Coordinator: NSObject, WKScriptMessageHandler, WKNavigationDelegate, WKUIDelegate {
        private let onEvent: @MainActor (Turnstile.Event) -> Void

        init(onEvent: @escaping @MainActor (Turnstile.Event) -> Void) { self.onEvent = onEvent }

        func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
            guard message.frameInfo.isMainFrame, let event = Turnstile.Event(message: message.body) else { return }
            onEvent(event)
        }

        func webView(
            _ webView: WKWebView, decidePolicyFor action: WKNavigationAction
        ) async -> WKNavigationActionPolicy {
            // The widget's own frames may load; links must not replace it.
            action.navigationType == .linkActivated && action.targetFrame?.isMainFrame == true ? .cancel : .allow
        }

        /// The widget's Privacy and Terms links open in Safari.
        func webView(
            _ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
            for action: WKNavigationAction, windowFeatures: WKWindowFeatures
        ) -> WKWebView? {
            if let url = action.request.url, url.scheme == "https" { UIApplication.shared.open(url) }
            return nil
        }

        func webViewWebContentProcessDidTerminate(_ webView: WKWebView) { onEvent(.failed) }
    }
}
#endif
