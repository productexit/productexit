import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Whether two-factor is on, and what can be done about it.
struct TwoFactorView: View {
    let status: Loader<TwoFactorStatus>
    /// The server wants that first.
    let isEmailConfirmed: Bool
    let confirmEmail: () -> Void

    var body: some View {
        LoadableView(status.state, retry: status.load) { status in
            List {
                if let error = self.status.reloadError { Section { ProblemText("This may be out of date. \(error)") } }
                if status.enabled { on(status) } else { off }
            }
            .accountList()
            .refreshable { await self.status.load() }
        }
        .background(Color.pePage.ignoresSafeArea())
        .navigationTitle("Two-factor")
        .navigationBarTitleDisplayMode(.inline)
        .task { await status.loadIfNeeded() }
    }

    @ViewBuilder
    private var off: some View {
        Section {
            Text("Two-factor is off").font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
            Text("With it on, logging in also takes a code from an authenticator app, so a stolen password isn't enough. The Passwords app on your iPhone can make the codes.")
                .foregroundStyle(Color.peTextSecondary)
        }
        Section {
            if isEmailConfirmed {
                NavigationLink("Turn on two-factor", value: AccountPage.twoFactorSetup).foregroundStyle(Color.brand)
            } else {
                Button("Confirm your email", action: confirmEmail)
            }
        } footer: {
            if !isEmailConfirmed { Text("Confirm your email first, then you can turn on two-factor.").font(.peSmall) }
        }
    }

    @ViewBuilder
    private func on(_ status: TwoFactorStatus) -> some View {
        Section {
            Label("Two-factor is on", systemImage: "checkmark.shield.fill").font(.pe(16, .semibold)).foregroundStyle(Color.peSuccess)
            if let date = status.enabledAt {
                LabeledContent("Since", value: date.formatted(date: .long, time: .omitted))
            }
            LabeledContent("Recovery codes left", value: "\(status.recoveryCodesLeft)")
        } footer: {
            Text("A recovery code logs you in once if you lose your authenticator app.").font(.peSmall)
        }
        Section {
            NavigationLink("Replace recovery codes", value: AccountPage.twoFactorChange(.replaceCodes))
            NavigationLink(value: AccountPage.twoFactorChange(.turnOff)) {
                Text("Turn off two-factor").foregroundStyle(Color.peDanger)
            }
        }
    }
}

/// Replacing the recovery codes or turning two-factor off: both need a fresh code.
struct TwoFactorChangeView: View {
    private let finish: () -> Void
    @State private var change: TwoFactorChange

    /// - Parameter finish: they are done here.
    init(_ kind: TwoFactorChange.Kind, client: APIClient, finish: @escaping () -> Void) {
        self.finish = finish
        _change = State(initialValue: TwoFactorChange(kind, client: client))
    }

    var body: some View {
        if let codes = change.codes {
            RecoveryCodesView(codes: codes, finish: finish)
        } else {
            FormScreen {
                switch change.kind {
                case .replaceCodes: PageTitle("Replace recovery codes", subtitle: "You get new ones, and the ones you have stop working.")
                case .turnOff: PageTitle("Turn off two-factor", subtitle: "Logging in will need only your password again.")
                }
                SecondFactorForm(
                    instruction: "Enter the 6-digit code from your authenticator app.", notice: change.notice, isWorking: change.isWorking,
                    submitTitle: change.kind == .turnOff ? "Turn off two-factor" : "Make new codes"
                ) { factor in
                    await change.submit(factor)
                    announce(change.notice)
                    if change.isDone, change.codes == nil {
                        announce("Two-factor is off.")
                        finish()
                    }
                }
            }
            .staysWhile(change.isWorking) // or new recovery codes would come to nobody
        }
    }
}
