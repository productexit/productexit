import MarketplaceCore
import ProductExitKit
import SafariServices
import SwiftUI

/// Another company's page, in Safari's own view: the app can't see what is typed there. Show it as a full-screen cover,
/// so that a stray swipe can't close it.
struct BrowserSheet: View {
    let url: URL
    /// Any other host, or a page that isn't secure, isn't opened.
    let allowedHosts: [String]
    /// They are done with it: take this view away. They may not have finished what the page is for.
    let onClose: () -> Void

    var body: some View {
        if WebPage.isAllowed(url, hosts: allowedHosts) {
            SafariPage(url: url, onClose: onClose).ignoresSafeArea()
        } else {
            NavigationStack {
                MessageView(title: "This page wasn't opened", message: "Its address isn't one the app trusts.", systemImage: "lock.trianglebadge.exclamationmark")
                    .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Close", action: onClose) } }
            }
        }
    }
}

private struct SafariPage: UIViewControllerRepresentable {
    let url: URL
    let onClose: () -> Void

    func makeUIViewController(context: Context) -> SFSafariViewController {
        let page = SFSafariViewController(url: url)
        page.dismissButtonStyle = .done
        page.delegate = context.coordinator
        return page
    }

    func updateUIViewController(_ page: SFSafariViewController, context: Context) { context.coordinator.onClose = onClose }

    func makeCoordinator() -> Coordinator { Coordinator(onClose: onClose) }

    final class Coordinator: NSObject, SFSafariViewControllerDelegate {
        var onClose: () -> Void

        init(onClose: @escaping () -> Void) { self.onClose = onClose }

        func safariViewControllerDidFinish(_ controller: SFSafariViewController) { onClose() }
    }
}
