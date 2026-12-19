import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Stripe checks an ID and a selfie, on its own page. The app learns only how it went.
struct IdentityView: View {
    @State private var check: IdentityCheck
    private let session: SessionModel

    init(session: SessionModel) {
        self.session = session
        _check = State(initialValue: IdentityCheck(session: session))
    }

    var body: some View {
        FormScreen {
            PageTitle("Verify your identity", subtitle: "An identity badge then shows next to your name, so people know you are who you say.")
            state.card()
            if check.canStart {
                Text("You take a picture of a government ID and a selfie on Stripe's page. Stripe tells us only whether they match. We never see or store your ID.")
                    .foregroundStyle(Color.peTextSecondary)
            }
            VStack(alignment: .leading, spacing: 12) {
                if let notice = check.notice { NoticeView(text: notice) }
                if check.canStart {
                    SubmitButton(title: check.status == .rejected ? "Try again" : "Verify with Stripe", isWorking: check.isWorking) {
                        Task {
                            await check.start()
                            announce(check.notice)
                        }
                    }
                    Text("When Stripe says you're finished, tap Done at the top to come back here.")
                        .font(.peSmall)
                        .foregroundStyle(Color.peTextSecondary)
                } else if check.status == .pending {
                    Button("Check now") { Task { await check.refresh() } }.buttonStyle(.brand(.outline))
                }
            }
        }
        .task(id: check.status) { await check.watch() }
        .onChange(of: check.status) { announce(IdentityCheck.label(check.status)) }
        .fullScreenCover(isPresented: Binding(get: { check.page != nil }, set: { _ in })) {
            if let page = check.page {
                BrowserSheet(url: page, allowedHosts: WebPage.stripeHosts) { Task { await check.pageClosed() } }
            }
        }
    }

    @ViewBuilder
    private var state: some View {
        switch check.status {
        case .unverified:
            Label("Not verified yet", systemImage: "person.text.rectangle").foregroundStyle(Color.peInk)
        case .pending:
            VStack(alignment: .leading, spacing: 4) {
                Label("Stripe is checking your ID", systemImage: "hourglass").foregroundStyle(Color.peInk)
                Text("This usually takes a few minutes, and this page updates when it's done.").font(.peSmall).foregroundStyle(Color.peTextSecondary)
            }
        case .verified:
            Label("Your identity is verified", systemImage: "checkmark.seal.fill").foregroundStyle(Color.peSuccess)
        case .rejected:
            VStack(alignment: .leading, spacing: 4) {
                Label("Not verified", systemImage: "exclamationmark.triangle").foregroundStyle(Color.peInk)
                let reason = session.user?.identityError ?? ""
                Text(reason.isEmpty ? "Stripe couldn't verify your identity." : reason).font(.peSmall).foregroundStyle(Color.peTextSecondary)
            }
        case .unknown:
            Text("This version of the app doesn't know how your check stands. Update the app, or look on the website.")
                .foregroundStyle(Color.peTextSecondary)
        }
    }
}
