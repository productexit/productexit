import AdminCore
import ProductExitKit
import SwiftUI

struct AccountView: View {
    let model: SessionModel
    let user: User

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 24) {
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
                    Button("Sign out") { Task { await model.signOut() } }
                        .buttonStyle(.brand(.outline))
                }
                .frame(maxWidth: 560)
                .padding(20)
                .padding(.top, 12)
                .frame(maxWidth: .infinity)
            }
            .brandHeader(suffix: "Admin")
        }
    }
}
