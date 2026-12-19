import AdminCore
import ProductExitKit
import SwiftUI

/// Every account. The server shows it to admins only.
struct UsersView: View {
    let env: AdminEnvironment
    var text = ""
    @State private var filter = UserFilter()

    var body: some View {
        StaffListScreen(
            title: "Accounts", prompt: "Name, email, or account id", text: text, scope: "\(filter)",
            count: { $0 == 1 ? "1 account" : "\($0.formatted()) accounts" },
            fetch: { [client = env.client, filter] in try await StaffUsersAPI.page(client, filter: filter, text: $0, cursor: $1) }
        ) {
            FilterChips(label: "Role", options: [
                .init(value: nil, title: "Any role"), .init(value: .user, title: "Users"), .init(value: .support, title: "Support"), .init(value: .admin, title: "Admins"),
            ], selection: $filter.role)
            FilterChips(label: "Status", options: [
                .init(value: nil, title: "Any status"), .init(value: false, title: "Active"), .init(value: true, title: "Suspended"),
            ], selection: $filter.isSuspended)
        } row: {
            UserRow(user: $0)
        }
    }
}

struct UserRow: View {
    let user: StaffUser

    var body: some View {
        RowLink(.user(user.id)) { UserSummary(user: user) }
    }
}

struct UserSummary: View {
    let user: StaffUser

    var body: some View {
        HStack(alignment: .top, spacing: 14) {
            InitialsAvatar(user.displayName, size: 40)
            VStack(alignment: .leading, spacing: 4) {
                Text(user.displayName).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                Text(user.email).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                FlowLayout {
                    if user.platformRole.isStaff { Badge(user.platformRole.label, tone: .brand) }
                    if user.kycStatus == .verified { Badge("Identity verified", tone: .green) }
                    if user.isSuspended { Badge("Suspended", tone: .orange) }
                }
                Text("Joined \(user.createdAt.day)").font(.peCaption).foregroundStyle(Color.peTextMuted)
            }
        }
    }
}
