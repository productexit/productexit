import SwiftUI

/// The system's share sheet, for when it matters whether they went through with it. `ShareLink` doesn't say.
struct ShareSheet: UIViewControllerRepresentable {
    let item: Any
    /// Such as copying, for a secret: the system's own Copy would keep it for good and share it with their other devices.
    var excluding: [UIActivity.ActivityType] = []
    /// With true when they saved or sent it, and false when they closed it.
    let onFinish: (Bool) -> Void

    func makeUIViewController(context: Context) -> UIActivityViewController {
        let sheet = UIActivityViewController(activityItems: [item], applicationActivities: nil)
        sheet.excludedActivityTypes = excluding
        sheet.completionWithItemsHandler = { _, isDone, _, _ in onFinish(isDone) }
        return sheet
    }

    func updateUIViewController(_ sheet: UIActivityViewController, context: Context) {}
}
