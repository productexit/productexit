import AdminCore
import ProductExitKit
import SwiftUI

/// A titled card.
struct SectionCard<Content: View>: View {
    let title: String
    var detail: String?
    @ViewBuilder let content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                Text(title).headingStyle(18).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                if let detail { Secondary(detail) }
            }
            content
        }
        .card()
    }
}

/// Quieter text.
struct Secondary: View {
    let text: String
    init(_ text: String) { self.text = text }
    var body: some View {
        Text(text).font(.peSmall).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
    }
}

/// Text people wrote: whole, and selectable.
struct Prose: View {
    let text: String
    init(_ text: String) { self.text = text }
    var body: some View {
        Text(text).font(.peBody).foregroundStyle(Color.peInk).textSelection(.enabled).fixedSize(horizontal: false, vertical: true)
    }
}

/// Facts, label above value.
struct Fact: Identifiable {
    let label: String
    let value: String
    var route: AdminRoute?
    var url: URL?
    var isCode = false
    var canCopy = false

    var id: String { label }

    init(_ label: String, _ value: String, route: AdminRoute? = nil, url: URL? = nil, isCode: Bool = false, canCopy: Bool = false) {
        self.label = label
        self.value = value.isEmpty ? "None" : value
        self.route = route
        self.url = value.isEmpty ? nil : url
        self.isCode = isCode
        self.canCopy = canCopy && !value.isEmpty
    }
}

struct FactList: View {
    let facts: [Fact]
    init(_ facts: [Fact]) { self.facts = facts }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            ForEach(facts) { fact in
                HStack(alignment: .center) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(fact.label).font(.peCaption).foregroundStyle(Color.peTextMuted)
                        value(fact)
                    }
                    .accessibilityElement(children: .combine)
                    if fact.canCopy {
                        Spacer(minLength: 8)
                        CopyButton(text: fact.value, label: fact.label)
                    }
                }
            }
        }
    }

    @ViewBuilder private func value(_ fact: Fact) -> some View {
        let text = Text(fact.value).font(fact.isCode ? .peMono(14) : .peBody)
        if let route = fact.route {
            NavigationLink(value: route) { text.foregroundStyle(Color.brand).multilineTextAlignment(.leading).frame(minHeight: 44) }
        } else if let url = fact.url {
            Link(destination: url) { text.foregroundStyle(Color.brand).multilineTextAlignment(.leading).frame(minHeight: 44) }
        } else {
            text.foregroundStyle(Color.peInk).textSelection(.enabled)
        }
    }
}

struct CopyButton: View {
    let text: String
    let label: String
    @State private var isCopied = false

    var body: some View {
        Button {
            UIPasteboard.general.string = text
            isCopied = true
            AccessibilityNotification.Announcement("Copied").post()
        } label: {
            Image(systemName: isCopied ? "checkmark" : "doc.on.doc").frame(width: 44, height: 44).contentShape(.rect)
        }
        .foregroundStyle(Color.brand)
        .accessibilityLabel("Copy \(label)")
        .task(id: isCopied) {
            guard isCopied else { return }
            try? await Task.sleep(for: .seconds(2))
            isCopied = false
        }
    }
}

/// A card that opens something.
struct RowLink<Content: View>: View {
    let route: AdminRoute
    @ViewBuilder let content: Content

    init(_ route: AdminRoute, @ViewBuilder content: () -> Content) {
        self.route = route
        self.content = content()
    }

    var body: some View {
        NavigationLink(value: route) {
            HStack(spacing: 12) {
                content.frame(maxWidth: .infinity, alignment: .leading).multilineTextAlignment(.leading)
                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
            }
            .card(padding: 16)
        }
        .buttonStyle(.card)
        .accessibilityElement(children: .combine)
    }
}

/// One choice from a few, as chips that scroll sideways.
struct FilterChips<Value: Hashable>: View {
    struct Option: Identifiable {
        let value: Value
        let title: String
        var count = 0
        var id: Value { value }
    }

    let label: String
    let options: [Option]
    @Binding var selection: Value

    var body: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 8) {
                ForEach(options) { option in
                    let isSelected = option.value == selection
                    Button { selection = option.value } label: {
                        Text(option.count > 0 ? "\(option.title) \(option.count)" : option.title)
                            .font(.pe(14, .semibold, relativeTo: .subheadline))
                            .foregroundStyle(isSelected ? Color.onInk : Color.peInk)
                            .padding(.horizontal, 14)
                            .frame(minHeight: 36)
                            .background(isSelected ? Color.peInk : Color.peSurface, in: .capsule)
                            .overlay { Capsule().strokeBorder(isSelected ? .clear : Color.peBorderStrong) }
                            .frame(minHeight: 44)
                            .contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                    .accessibilityAddTraits(isSelected ? .isSelected : [])
                }
            }
        }
        .scrollIndicators(.hidden)
        .scrollClipDisabled()
        .accessibilityElement(children: .contain)
        .accessibilityLabel(label)
    }
}

struct ErrorText: View {
    let message: String
    init(_ message: String) { self.message = message }

    var body: some View {
        Label(message, systemImage: "exclamationmark.circle.fill")
            .font(.peSmall)
            .foregroundStyle(Color.peDanger)
            .fixedSize(horizontal: false, vertical: true)
            .onChange(of: message, initial: true) { AccessibilityNotification.Announcement(message).post() }
    }
}

/// Something to know before reading on.
struct Notice: View {
    enum Tone { case plain, good, warning, danger }
    let text: String
    var title: String?
    var tone = Tone.plain

    init(_ text: String, title: String? = nil, tone: Tone = .plain) {
        self.text = text
        self.title = title
        self.tone = tone
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if let title { Text(title).font(.pe(15, .semibold)).foregroundStyle(ink) }
            if !text.isEmpty {
                Text(text).font(.peSmall).foregroundStyle(tone == .plain ? Color.peTextSecondary : Color.peInk)
                    .fixedSize(horizontal: false, vertical: true).textSelection(.enabled)
            }
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(fill, in: .rect(cornerRadius: 12))
        .accessibilityElement(children: .combine)
    }

    private var ink: Color {
        switch tone {
        case .plain, .warning: .peInk
        case .good: .peSuccess
        case .danger: .peDanger
        }
    }

    private var fill: Color {
        switch tone {
        case .plain: .brandTint
        case .good: .goodTint
        case .warning: .warningTint
        case .danger: .peDangerTint
        }
    }
}

/// A labelled box to type in.
struct InputField: View {
    let label: String
    @Binding var text: String
    var prompt = ""
    var help: String?
    var limit: Int?
    /// More than one makes it grow as you type.
    var lines = 1
    var isCode = false
    var keyboard = UIKeyboardType.default

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label).font(.pe(14, .medium, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary).accessibilityHidden(true)
            TextField(prompt, text: $text, axis: lines > 1 ? .vertical : .horizontal)
                .lineLimit(lines > 1 ? lines...max(lines, 12) : 1...1)
                .font(isCode ? .peMono(15) : .peBody)
                .keyboardType(keyboard)
                .autocorrectionDisabled(isCode)
                .textInputAutocapitalization(isCode ? .never : .sentences)
                .padding(12)
                .frame(minHeight: 48)
                .background(Color.peSurface, in: .rect(cornerRadius: 10))
                .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(isTooLong ? Color.peDanger : Color.peTextMuted) }
                .accessibilityLabel(label)
                .accessibilityHint(help ?? "")
            if let help { Text(help).font(.peCaption).foregroundStyle(Color.peTextMuted).accessibilityHidden(true) }
            if let limit, text.count > limit * 3 / 4 {
                Text("\(text.count) of \(limit)").font(.peCaption).foregroundStyle(isTooLong ? Color.peDanger : Color.peTextMuted)
            }
        }
    }

    private var isTooLong: Bool { limit.map { text.count > $0 } ?? false }
}

/// One choice from a few, each with room to explain itself.
struct Choices<Value: Hashable>: View {
    struct Option: Identifiable {
        let value: Value
        let title: String
        var detail = ""
        var isEnabled = true
        var id: Value { value }
    }

    let label: String
    let options: [Option]
    @Binding var selection: Value

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(label).font(.pe(14, .medium, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary)
            ForEach(options) { option in
                let isSelected = option.value == selection
                Button { selection = option.value } label: {
                    HStack(alignment: .top, spacing: 12) {
                        Image(systemName: isSelected ? "largecircle.fill.circle" : "circle")
                            .foregroundStyle(isSelected ? Color.brand : Color.peTextMuted).accessibilityHidden(true)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(option.title).font(.pe(16, .medium)).foregroundStyle(Color.peInk)
                            if !option.detail.isEmpty { Secondary(option.detail) }
                        }
                        .multilineTextAlignment(.leading)
                        Spacer(minLength: 0)
                    }
                    .padding(.vertical, 8)
                    .frame(minHeight: 44)
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .disabled(!option.isEnabled)
                .opacity(option.isEnabled ? 1 : 0.55)
                .accessibilityAddTraits(isSelected ? .isSelected : [])
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(label)
    }
}
