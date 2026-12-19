import ProductExitKit
import SwiftUI

/// The server refuses staff routes until the account has two-factor on, which only the website can do.
struct TwoFactorRequiredView: View {
    let retry: @MainActor () async -> Void

    var body: some View {
        MessageView(
            title: "Turn on two-factor",
            message: "Staff accounts need two-factor sign-in. Turn it on under Security on the Product Exit website, then try again.",
            systemImage: "lock.shield",
            retry: retry
        )
    }
}
