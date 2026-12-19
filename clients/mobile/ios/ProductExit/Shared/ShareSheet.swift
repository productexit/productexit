import SwiftUI

/// The system's share sheet, for when it matters whether they went through with it. `ShareLink` doesn't say.
struct ShareSheet: UIViewControllerRepresentable {
    let item: Any
    /// With true when they saved or sent it, and false when they closed it.
    let onFinish: (Bool) -> Void

    func makeUIViewController(context: Context) -> UIActivityViewController {
        let sheet = UIActivityViewController(activityItems: [item], applicationActivities: nil)
        sheet.completionWithItemsHandler = { _, isDone, _, _ in onFinish(isDone) }
        return sheet
    }

    func updateUIViewController(_ sheet: UIActivityViewController, context: Context) {}
}
