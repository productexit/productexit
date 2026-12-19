import AdminCore
import ProductExitKit
import SwiftUI

/// Every account. The server shows it to admins only, and says so to support staff.
struct UsersView: View {
    let env: AdminEnvironment

    var body: some View {
        StaffListScreen(
            title: "Accounts", prompt: "Name, email, or account id",
            count: { $0 == 1 ? "1 account" : "\($0.formatted()) accounts" },
            fetch: { [client = env.client] in try await StaffUsersAPI.page(client, text: $0, cursor: $1) },
            row: UserRow.init
        )
    }
}

private struct UserRow: View {
    let user: StaffUser

    init(_ user: StaffUser) { self.user = user }

    var body: some View {
        HStack(alignment: .top, spacing: 14) {
            InitialsAvatar(user.displayName, size: 44)
            VStack(alignment: .leading, spacing: 4) {
                Text(user.displayName).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                Text(user.email).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                Text("Joined \(user.createdAt.formatted(date: .abbreviated, time: .omitted))")
                    .font(.peSmall).foregroundStyle(Color.peTextMuted)
                FlowLayout {
                    if user.platformRole.isStaff { Badge(user.platformRole.label, tone: .brand) }
                    if user.kycStatus == .verified { Badge("Identity verified", tone: .green) }
                    if user.isSuspended { Badge("Suspended", tone: .orange) }
                }
            }
        }
    }
}
