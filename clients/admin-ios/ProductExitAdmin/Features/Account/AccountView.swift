import AdminCore
import ProductExitKit
import SwiftUI

struct AccountView: View {
    let env: AdminEnvironment
    private var user: User { env.user }

    var body: some View {
        ScreenScroll {
            PageTitle("Account")
            HStack(spacing: 16) {
                InitialsAvatar(user.displayName)
                VStack(alignment: .leading, spacing: 4) {
                    Text(user.displayName).headingStyle(18).foregroundStyle(Color.peInk)
                    Text(user.email).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                    Badge(user.platformRole.label, tone: .brand).padding(.top, 4)
                }
            }
            .card()
            .accessibilityElement(children: .combine)
            AlertsCard(env: env)
            Button("Sign out") {
                RecentSearches(userID: user.id).clear()
                DocumentButton.discardAll()
                Task { await env.model.signOut() }
            }
                .buttonStyle(.brand(.outline))
        }
        .brandHeader(suffix: "Admin")
    }
}
