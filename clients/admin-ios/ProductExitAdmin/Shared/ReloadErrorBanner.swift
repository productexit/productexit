import SwiftUI

/// A refresh failed, so what is on screen may be out of date.
struct ReloadErrorBanner: View {
    let message: String

    var body: some View {
        Label("Couldn't refresh. \(message)", systemImage: "exclamationmark.triangle.fill")
            .font(.footnote)
            .padding()
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(.bar)
            .onChange(of: message, initial: true) {
                AccessibilityNotification.Announcement("Couldn't refresh. \(message)").post()
            }
    }
}
