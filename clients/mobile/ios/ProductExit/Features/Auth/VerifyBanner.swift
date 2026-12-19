import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Above the tabs until the email address is confirmed. Tapping it opens `ConfirmEmailView`.
struct VerifyBanner: View {
    let confirmation: EmailConfirmation
    let email: String

    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        // Side by side there would be no room for large text.
        let layout = textSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 0)) : AnyLayout(HStackLayout(spacing: 12))
        VStack(spacing: 0) {
            layout {
                Button(action: confirmation.present) { message }
                    .buttonStyle(.plain)
                    .accessibilityHint("Shows how to confirm it")
                LinkButton(confirmation.isSending ? "Sending…" : "Resend") {
                    Task {
                        await confirmation.resend()
                        if let result = confirmation.sendResult { AccessibilityNotification.Announcement(result).post() }
                    }
                }
                .accessibilityLabel("Resend the confirmation email")
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 6)
            Hairline()
        }
        .background(Color.brandTint.ignoresSafeArea(edges: .top))
    }

    private var message: some View {
        HStack(spacing: 12) {
            Image(systemName: "envelope").foregroundStyle(Color.brand).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text("Confirm your email").font(.pe(14, .semibold, relativeTo: .subheadline)).foregroundStyle(Color.peInk)
                Text(confirmation.sendResult ?? "We sent a link to \(email).")
                    .font(.peSmall)
                    .foregroundStyle(confirmation.sendProblem == nil ? Color.peTextSecondary : .peDanger)
                    .lineLimit(textSize.isAccessibilitySize ? nil : 3)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .frame(minHeight: 44)
        .contentShape(.rect)
        .accessibilityElement(children: .combine)
    }
}
