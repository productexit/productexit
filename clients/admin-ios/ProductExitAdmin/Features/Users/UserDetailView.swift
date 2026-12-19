import AdminCore
import ProductExitKit
import SwiftUI

/// One account: who they are, what they've done, and the controls.
struct UserDetailView: View {
    let env: AdminEnvironment
    let id: String

    var body: some View {
        LoadedScreen("Account") { [client = env.client, id] in
            try await StaffUsersAPI.detail(client, id: id)
        } content: { user, reload in
            UserContent(env: env, user: user, reload: reload)
        }
    }
}

private struct UserContent: View {
    let env: AdminEnvironment
    let user: StaffUserDetail
    let reload: Reload
    @State private var confirmation: Confirmation?
    @State private var sheet: Sheet?
    @State private var result: SuspensionResult?

    private enum Sheet: Identifiable { case role, share; var id: Self { self } }
    private var client: APIClient { env.client }
    private var state: SuspendState { SuspendState(user, currentUserID: env.user.id) }

    var body: some View {
        ScreenScroll {
            if let result { Notice(result.notice, tone: result.emailSent ? .good : .warning) }
            header
            if let date = user.suspendedAt { Notice(user.suspensionReason, title: "Suspended \(date.day)", tone: .danger) }
            if let date = user.emailSuppressedAt { suppression(date) }
            SectionCard(title: "Account") {
                FactList([
                    Fact("Joined", user.createdAt.day), Fact("Last signed in", user.lastSignInAt?.moment ?? "Never"),
                    Fact("Identity", user.kycStatus.label), Fact("Background check", user.backgroundCheckStatus.rawValue.capitalizedFirst),
                    Fact("Listings", user.listingCount.formatted()), Fact("Offers made", user.offersMade.formatted()),
                    Fact("Deals", "\(user.dealsAsBuyer) as buyer, \(user.dealsAsSeller) as seller"),
                    Fact("Account id", user.id, isCode: true, canCopy: true),
                ])
            }
            role
            successFee
            referralShare
            SectionCard(title: "Purchases and grants", detail: "Plans and features this account has bought or been given.") {
                NavigationLink("Entitlements", value: AdminRoute.entitlements(userID: user.id, name: user.displayName)).buttonStyle(.brand(.outline))
            }
            activity
        }
        .actionBar(actions)
        .confirmation($confirmation, reload: reload)
        .sheet(item: $sheet) {
            switch $0 {
            case .role: RoleEditor(env: env, user: user, reload: reload)
            case .share: ReferralShareEditor(client: client, user: user, reload: reload)
            }
        }
    }

    private var header: some View {
        HStack(alignment: .top, spacing: 16) {
            InitialsAvatar(user.displayName)
            VStack(alignment: .leading, spacing: 6) {
                Text(user.displayName).headingStyle(24).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                if let url = URL(string: "mailto:\(user.email)") { Link(user.email, destination: url).font(.peBody) }
                FlowLayout {
                    Badge(user.platformRole.label, tone: user.platformRole.isStaff ? .brand : .neutral)
                    if user.kycStatus == .verified { Badge("Identity verified", tone: .green) }
                    if user.suspendedAt != nil { Badge("Suspended", tone: .orange) }
                    if user.emailSuppressedAt != nil { Badge("Email suppressed", tone: .amber) }
                }
            }
        }
        .card()
    }

    private func suppression(_ date: Date) -> some View {
        SectionCard(title: "Email suppressed") {
            Secondary("Resend reported \(user.emailSuppressedReason?.label ?? "a hard bounce or spam complaint") on \(date.day). Outbox mail, the newsletter and other notices are not sent. Password reset, address confirmation and suspension notices still go out.")
            ActionButton("Clear suppression", reload: reload) { try await StaffUsersAPI.clearEmailSuppression(client, id: user.id) }
        }
    }

    private var role: some View {
        SectionCard(title: "Role", detail: "Admin opens this portal. Support is for staff who don't grant roles.") {
            Text(user.platformRole.label).font(.peBody).foregroundStyle(Color.peInk)
            Button("Change role…") { sheet = .role }.buttonStyle(.brand(.outline))
        }
    }

    private var successFee: some View {
        let standard = percent(user.successFeeBps)
        return SectionCard(title: "Success fee") {
            Secondary((user.successFeeWaived
                ? "The success fee is waived: deals on their listings carry no Product Exit fee on Escrow.com."
                : "Pays the standard \(standard) success fee when they sell.") + " A change applies to deals opened from now on. Deals already open keep their fee.")
            Button(user.successFeeWaived ? "Charge the \(standard) fee again…" : "Waive the success fee…") {
                let waive = !user.successFeeWaived
                confirmation = Confirmation(
                    title: waive ? "Waive \(user.displayName)'s success fee?" : "Charge \(user.displayName) the \(standard) fee again?",
                    message: "This applies to deals opened from now on. Deals already open keep their fee.", button: waive ? "Waive the fee" : "Charge the fee"
                ) { _ in try await StaffUsersAPI.setSuccessFeeWaiver(client, id: user.id, waive) }
            }
            .buttonStyle(.brand(.outline))
        }
    }

    private var referralShare: some View {
        let standard = percent(user.referralDefaultBps)
        return SectionCard(title: "Referral share") {
            Secondary((user.referralRewardBps.map { "Earns a negotiated \(percent($0)) of the success fee (standard is \(standard))." }
                ?? "Earns the standard \(standard) of the success fee on sales by sellers they refer.")
                + " A change applies to rewards earned from now on. Rewards already earned keep their amount.")
            Button("Change share…") { sheet = .share }.buttonStyle(.brand(.outline))
            if user.referralRewardBps != nil {
                ActionButton("Use the standard share", reload: reload) { try await StaffUsersAPI.setReferralReward(client, id: user.id, basisPoints: nil) }
            }
        }
    }

    private var activity: some View {
        SectionCard(title: "Admin activity") {
            if user.activity.isEmpty { Secondary("Nothing yet.") }
            ForEach(user.activity) { entry in
                VStack(alignment: .leading, spacing: 2) {
                    Text(entry.label).font(.pe(16, .medium)).foregroundStyle(Color.peInk)
                    Secondary("\(entry.actorName) · \(entry.createdAt.moment)")
                    if !entry.detail.isEmpty { Prose(entry.detail) }
                }
            }
            NavigationLink("Search the audit log", value: AdminRoute.audit(AuditFilter(entity: "user", entityID: user.id))).buttonStyle(.brand(.outline))
            NavigationLink("Actions by this person", value: AdminRoute.audit(AuditFilter(actorID: user.id))).buttonStyle(.brand(.outline))
        }
    }

    private var actions: [ActionItem] {
        switch state {
        case .canSuspend:
            [ActionItem("Suspend account…", "person.slash", isDestructive: true) {
                confirmation = Confirmation(
                    title: "Suspend \(user.displayName)",
                    message: "Signs them out everywhere and blocks sign-in. Their listings and offers come off the market. They see your reason word for word, in the email to \(user.email) and when they try to sign in.",
                    button: "Suspend and email", isDestructive: true, reason: .init(label: "Reason", limit: 1000, lines: 5)
                ) { result = try await StaffUsersAPI.suspend(client, id: user.id, reason: $0.reason) }
            }]
        case .canReinstate:
            [ActionItem("Reinstate account…", "person.badge.plus") {
                confirmation = Confirmation(
                    title: "Reinstate \(user.displayName)?",
                    message: "Lets them sign in again and emails them that the suspension is lifted. Listings taken down by it return as drafts.", button: "Reinstate account"
                ) { _ in result = try await StaffUsersAPI.reinstate(client, id: user.id) }
            }]
        case .isAdmin, .isYou: []
        }
    }
}

private struct RoleEditor: View {
    let env: AdminEnvironment
    let user: StaffUserDetail
    let reload: Reload
    @State private var role: PlatformRole

    init(env: AdminEnvironment, user: StaffUserDetail, reload: @escaping Reload) {
        self.env = env
        self.user = user
        self.reload = reload
        _role = State(initialValue: user.platformRole)
    }

    private var isYou: Bool { user.id == env.user.id }

    var body: some View {
        EditorScreen(
            title: "Change role", saveTitle: "Change", isDirty: role != user.platformRole,
            save: {
                try await StaffUsersAPI.setRole(env.client, id: user.id, role)
                // This sign-in still says admin.
                if isYou { await env.model.signOut() }
            }, reload: reload
        ) {
            Text(user.displayName).headingStyle().foregroundStyle(Color.peInk)
            Choices(label: "Role", options: [
                .init(value: .user, title: "User", detail: "No access to this portal."),
                .init(value: .support, title: "Support", detail: "Reads the queues and adds notes. Can't act or grant roles."),
                .init(value: .admin, title: "Admin", detail: "Everything, including money, roles and settings."),
            ], selection: $role)
            if isYou, role != .admin {
                Notice("This is your own account. You lose admin access at once and are signed out.", tone: .danger)
            }
        }
    }
}

private struct ReferralShareEditor: View {
    let client: APIClient
    let user: StaffUserDetail
    let reload: Reload
    @State private var text: String

    init(client: APIClient, user: StaffUserDetail, reload: @escaping Reload) {
        self.client = client
        self.user = user
        self.reload = reload
        _text = State(initialValue: user.referralRewardBps.map { FormParsing.text(basisPoints: $0) } ?? "")
    }

    private var basisPoints: Int? { FormParsing.basisPoints(text) }

    var body: some View {
        EditorScreen(
            title: "Referral share", isDirty: !text.isEmpty && basisPoints != user.referralRewardBps, canSave: basisPoints != nil,
            save: { try await StaffUsersAPI.setReferralReward(client, id: user.id, basisPoints: basisPoints) }, reload: reload
        ) {
            Text(user.displayName).headingStyle().foregroundStyle(Color.peInk)
            InputField(
                label: "Share of the success fee (%)", text: $text, prompt: FormParsing.text(basisPoints: user.referralDefaultBps),
                help: "From 0 to 100, with up to two decimals.", keyboard: .numbersAndPunctuation
            )
            Secondary("A change applies to rewards earned from now on. Rewards already earned keep their amount.")
        }
    }
}
