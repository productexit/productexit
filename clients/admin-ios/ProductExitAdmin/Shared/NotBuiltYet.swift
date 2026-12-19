import ProductExitKit
import SwiftUI

/// Stands in for a tab nobody has written yet.
struct NotBuiltYet: View {
    let title: String
    let message: String
    let systemImage: String

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 24) {
                    PageTitle(title)
                    MessageCard(title: "Not built yet", message: message, systemImage: systemImage)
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
