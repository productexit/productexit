import ProductExitKit
import SwiftUI

struct AccountView: View {
    @Environment(SessionModel.self) private var session

    var body: some View {
        NavigationStack {
            SignedInContent(title: "Account", prompt: "Sign in to make offers, message sellers and manage your listings.", systemImage: "person.crop.circle") { user in
                ScrollView {
                    VStack(alignment: .leading, spacing: 24) {
                        PageTitle("Account")
                        HStack(spacing: 16) {
                            InitialsAvatar(user.displayName)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(user.displayName).headingStyle(18).foregroundStyle(Color.peInk)
                                Text(user.email).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                            }
                        }
                        .card()
                        .accessibilityElement(children: .combine)
                        Button("Sign out") { Task { await session.signOut() } }
                            .buttonStyle(.brand(.outline))
                    }
                    .frame(maxWidth: 560)
                    .padding(20)
                    .padding(.top, 12)
                    .frame(maxWidth: .infinity)
                }
            }
            .brandHeader()
        }
    }
}
