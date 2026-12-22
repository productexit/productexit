import MarketplaceCore
import ProductExitKit
import SwiftUI

/// What Account leads to. Each is at most two taps away.
enum AccountPage: Hashable {
    case profile, email, identity, buyerProfile, proofOfFunds, invitations
    case password, twoFactor, twoFactorSetup, twoFactorChange(TwoFactorChange.Kind), blocked
    case notifications, data, delete
    case help, legal(LegalKind)
}

extension AccountPage {
    /// Where a link to the account opens. Signed out, only help and legal text are there.
    static func path(to link: AccountLink, signedIn: Bool) -> [AccountPage] {
        switch link {
        case .help: [.help]
        case .legal(let kind): [.legal(kind)]
        case .home: []
        case .profile: signedIn ? [.profile] : []
        case .buyerProfile: signedIn ? [.buyerProfile] : []
        case .notifications: signedIn ? [.notifications] : []
        }
    }
}

/// The account sheet, laid out like iOS Settings. Help works signed out.
struct AccountView: View {
    let notices: AccountNotices
    let settings: NotificationSettings

    @Environment(SessionModel.self) private var session
    @Environment(\.dismiss) private var dismiss
    @Environment(AppNavigation.self) private var navigator
    @State private var path: [AccountPage] = []

    var body: some View {
        NavigationStack(path: $path) {
            Group {
                if let user = session.user {
                    AccountHome(user: user, session: session, notices: notices, settings: settings, path: $path)
                        .id(user.id) // a different person gets fresh state
                } else {
                    SignedOutAccount(session: session)
                        .navigationDestination(for: AccountPage.self) { page in
                            switch page {
                            case .legal(let kind): LegalDocumentView(client: session.client, kind: kind)
                            default: HelpView(client: session.client)
                            }
                        }
                }
            }
            .navigationTitle("Account")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } } }
        }
        .onChange(of: session.user?.id) { path = [] }
        // A link to a page of the account, such as a notification about the buyer profile.
        .onChange(of: navigator.account, initial: true) {
            guard let link = navigator.account else { return }
            navigator.account = nil
            path = AccountPage.path(to: link, signedIn: session.user != nil)
        }
    }
}

private struct SignedOutAccount: View {
    let session: SessionModel
    @Environment(SignInPrompt.self) private var signIn

    var body: some View {
        List {
            switch session.phase {
            case .restoring, .signedIn:
                ProgressView("Loading").frame(maxWidth: .infinity)
            case .offline(let message):
                Section {
                    Text("Couldn't sign you in").font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                    Text(message).foregroundStyle(Color.peTextSecondary)
                    Button("Try again") { Task { await session.restore() } }
                }
            case .signedOut, .mfaRequired:
                Section {
                    if case .signedOut(let message?) = session.phase {
                        Label { Text(message) } icon: { Image(systemName: "info.circle").foregroundStyle(Color.brand) }
                            .foregroundStyle(Color.peInk)
                            .accessibilityElement(children: .combine)
                    } else {
                        Text("Log in to make offers, message sellers and manage your listings.").foregroundStyle(Color.peTextSecondary)
                    }
                    Button("Log in") { signIn.present(.login) }
                    Button("Create an account") { signIn.present(.signup) }
                }
            }
            Section { AccountRow("Help", systemImage: "questionmark.circle", page: .help) }
        }
        .accountList()
    }
}

private struct AccountHome: View {
    let user: User
    let session: SessionModel
    let notices: AccountNotices
    let settings: NotificationSettings
    @Binding var path: [AccountPage]
    @State private var twoFactor: Loader<TwoFactorStatus>
    @State private var buyerProfile: Loader<BuyerProfile>
    @State private var isSigningOut = false

    init(user: User, session: SessionModel, notices: AccountNotices, settings: NotificationSettings, path: Binding<[AccountPage]>) {
        self.user = user
        self.session = session
        self.notices = notices
        self.settings = settings
        _path = path
        let api = AccountAPI(client: session.client)
        _twoFactor = State(initialValue: Loader { try await api.twoFactor() })
        let buyer = BuyerAPI(client: session.client)
        _buyerProfile = State(initialValue: Loader { try await buyer.profile() })
    }

    var body: some View {
        List {
            Section {
                NavigationLink(value: AccountPage.profile) {
                    HStack(spacing: 16) {
                        ProfileAvatar(user: user, size: 56)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(user.displayName).headingStyle(18).foregroundStyle(Color.peInk)
                            Text("Name, photo, about you").font(.peSmall).foregroundStyle(Color.peTextSecondary)
                        }
                    }
                    .padding(.vertical, 4)
                    .accessibilityElement(children: .combine)
                    .accessibilityHint("Edits your profile")
                }
            }
            Section {
                AccountRow("Email", systemImage: "envelope", value: user.email, page: .email)
                if notices.confirmation.isNeeded {
                    Button { notices.confirmation.present() } label: {
                        Label("Confirm your email", systemImage: "exclamationmark.circle").foregroundStyle(Color.peDanger)
                    }
                }
                AccountRow("Identity", systemImage: "person.text.rectangle", value: IdentityCheck.label(user.kycStatus), page: .identity)
                AccountRow(
                    "Buyer profile", systemImage: "briefcase", value: buyerProfile.state.value.map(BuyerProfileDraft.label), page: .buyerProfile
                )
            }
            Section("Security and privacy") {
                AccountRow("Password", systemImage: "key", page: .password)
                AccountRow(
                    "Two-factor", systemImage: "lock.shield", value: TwoFactorStatus.label(twoFactor.state), page: .twoFactor
                )
                AccountRow("Blocked people", systemImage: "hand.raised", page: .blocked)
            }
            Section {
                AccountRow("Emails and currency", systemImage: "bell", value: settings.summary, page: .notifications)
                PushNotificationsRow()
            } header: {
                Text("Preferences")
            } footer: {
                PushNotificationsFooter()
            }
            Section("Your data") {
                AccountRow("Download your data", systemImage: "square.and.arrow.down", page: .data)
                NavigationLink(value: AccountPage.delete) {
                    Label("Delete account", systemImage: "trash").foregroundStyle(Color.peDanger)
                }
            }
            Section { AccountRow("Help and legal", systemImage: "questionmark.circle", page: .help) }
            Section {
                Button("Sign out") { isSigningOut = true }
                    .confirmationDialog("Sign out of Product Exit on this device?", isPresented: $isSigningOut, titleVisibility: .visible) {
                        Button("Sign out", role: .destructive) { Task { await session.signOut() } }
                    }
            } footer: {
                if let version = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String {
                    Text("Version \(version)").font(.peSmall)
                }
            }
        }
        .accountList()
        .refreshable { await reload() }
        .task { await reload() }
        .navigationDestination(for: AccountPage.self, destination: destination)
        // An invitation's listing.
        .navigationDestination(for: ListingRoute.self) { ListingPage(route: $0, api: ListingDetailAPI(client: session.client), settings: settings) }
    }

    private func reload() async {
        async let status: Void = twoFactor.load()
        async let preferences: Void = settings.load()
        async let buyer: Void = buyerProfile.load()
        await session.refreshUser()
        _ = await (status, preferences, buyer)
    }

    @ViewBuilder
    private func destination(_ page: AccountPage) -> some View {
        switch page {
        case .profile: EditProfileView(session: session, user: user)
        case .email:
            ChangeEmailView(session: session) {
                notices.confirmation.emailSent()
                if notices.confirmation.isNeeded { notices.confirmation.present() }
            }
        case .identity: IdentityView(session: session)
        case .buyerProfile: BuyerProfileView(session: session)
        case .proofOfFunds: ProofOfFundsView(session: session, proof: buyerProfile.state.value?.proof)
        case .invitations: InvitationsView(session: session, showsAccountLink: false).navigationTitle("Invitations")
        case .password: ChangePasswordView(session: session, email: user.email)
        case .twoFactor: TwoFactorView(status: twoFactor, isEmailConfirmed: user.emailVerified) { notices.confirmation.present() }
        case .twoFactorSetup:
            TwoFactorSetupView(client: session.client) { next in
                // Back to the status, or on to what is needed next.
                path = next.map { [.twoFactor, $0] } ?? [.twoFactor]
                Task { await twoFactor.load() }
            }
        case .twoFactorChange(let kind):
            TwoFactorChangeView(kind, client: session.client) {
                path = [.twoFactor]
                Task { await twoFactor.load() }
            }
        case .blocked: BlockedPeopleView(session: session)
        case .notifications: NotificationSettingsView(settings: settings)
        case .data: YourDataView(session: session, user: user)
        case .delete: DeleteAccountView(session: session, email: user.email)
        case .help: HelpView(client: session.client)
        case .legal(let kind): LegalDocumentView(client: session.client, kind: kind)
        }
    }
}

/// Whether iOS lets the app send push notifications. They are turned on and off in Settings, where this leads.
private struct PushNotificationsRow: View {
    @Environment(PushRegistration.self) private var push
    @Environment(\.openURL) private var openURL

    var body: some View {
        let label = LabeledContent {
            Text(push.permission.label).foregroundStyle(Color.peTextSecondary)
        } label: {
            Label("Push notifications", systemImage: "app.badge").foregroundStyle(Color.peInk)
        }
        switch push.permission {
        case .notDetermined:
            label.accessibilityElement(children: .combine)
        case .allowed, .denied:
            Button {
                if let url = URL(string: UIApplication.openNotificationSettingsURLString) { openURL(url) }
            } label: {
                label
            }
            .accessibilityHint("Opens Settings, where they are turned on or off")
        }
    }
}

private struct PushNotificationsFooter: View {
    @Environment(PushRegistration.self) private var push

    var body: some View {
        switch push.permission {
        case .notDetermined: Text("You'll be asked after your first offer, bid, NDA, message or watch. Alerts never show what anyone wrote.")
        case .denied: Text("Turn them on in Settings to hear about offers, bids and messages as they happen.")
        case .allowed: Text("Alerts say what happened, never what anyone wrote. Change them in Settings.")
        }
    }
}

/// A row that says what it is, how it stands, and opens its page.
struct AccountRow: View {
    private let title: String
    private let systemImage: String
    private let value: String?
    private let page: AccountPage
    @Environment(\.dynamicTypeSize) private var textSize

    init(_ title: String, systemImage: String, value: String? = nil, page: AccountPage) {
        self.title = title
        self.systemImage = systemImage
        self.value = value
        self.page = page
    }

    var body: some View {
        // Side by side there would be no room for large text.
        let layout = textSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(spacing: 12))
        NavigationLink(value: page) {
            layout {
                Label(title, systemImage: systemImage)
                    .foregroundStyle(Color.peInk)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .layoutPriority(1)
                if let value {
                    Text(value)
                        .foregroundStyle(Color.peTextSecondary)
                        .lineLimit(textSize.isAccessibilitySize ? nil : 1)
                        .truncationMode(.middle)
                }
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(title)
            .accessibilityValue(value ?? "")
        }
    }
}

extension View {
    /// Grouped rows in the brand's colours and type.
    func accountList() -> some View {
        listStyle(.insetGrouped)
            .scrollContentBackground(.hidden)
            .background(Color.pePage.ignoresSafeArea())
            .font(.peBody)
            .environment(\.defaultMinListRowHeight, 48)
            .navigationBarTitleDisplayMode(.inline)
    }
}
