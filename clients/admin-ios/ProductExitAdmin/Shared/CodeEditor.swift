import ProductExitKit
import SwiftUI
import UIKit

/// A text box that never changes what is typed: no curly quotes, dashes or corrections, which would break
/// placeholders and Markdown. It knows where the cursor is.
struct CodeEditor: UIViewRepresentable {
    let label: String
    @Binding var text: String
    @Binding var selection: NSRange

    func makeUIView(context: Context) -> UITextView {
        let view = UITextView()
        view.delegate = context.coordinator
        view.smartQuotesType = .no
        view.smartDashesType = .no
        view.smartInsertDeleteType = .no
        view.autocorrectionType = .no
        view.adjustsFontForContentSizeCategory = true
        view.backgroundColor = .clear
        view.textContainerInset = UIEdgeInsets(top: 12, left: 8, bottom: 12, right: 8)
        view.accessibilityLabel = label
        view.keyboardDismissMode = .interactive
        view.textColor = UIColor(Color.peInk)
        _ = Font.peMono(15) // Registers the typeface.
        view.font = UIFontMetrics(forTextStyle: .body).scaledFont(for: UIFont(name: "PEMono-Regular", size: 15) ?? .monospacedSystemFont(ofSize: 15, weight: .regular))
        return view
    }

    func updateUIView(_ view: UITextView, context: Context) {
        context.coordinator.parent = self
        if view.text != text {
            view.text = text
            view.selectedRange = selection
        }
    }

    func makeCoordinator() -> Coordinator { Coordinator(parent: self) }

    final class Coordinator: NSObject, UITextViewDelegate {
        var parent: CodeEditor
        init(parent: CodeEditor) { self.parent = parent }
        func textViewDidChange(_ view: UITextView) { parent.text = view.text }
        func textViewDidChangeSelection(_ view: UITextView) {
            // Setting the text moves the cursor too, in the middle of a view update. So read it afterwards.
            DispatchQueue.main.async { if self.parent.selection != view.selectedRange { self.parent.selection = view.selectedRange } }
        }
    }
}

extension View {
    func editorFrame(height: CGFloat = 360) -> some View {
        frame(height: height)
            .background(Color.peSurface, in: .rect(cornerRadius: 10))
            .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peTextMuted) }
    }
}
