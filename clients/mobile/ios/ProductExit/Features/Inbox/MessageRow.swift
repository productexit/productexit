import ImageIO
import MarketplaceCore
import ProductExitKit
import SwiftUI

/// One message: its markdown, its files, and on others' messages Like and Report.
struct MessageRow: View {
    let message: ChatMessage
    let isMine: Bool
    let senderName: String
    let canLike: Bool
    let canReport: Bool
    let isLiking: Bool
    let opening: String?
    let like: () -> Void
    let report: () -> Void
    let open: (MessageAttachment) -> Void

    var body: some View {
        HStack {
            if isMine { Spacer(minLength: 40) }
            VStack(alignment: .leading, spacing: 8) {
                Text(isMine ? "You" : senderName)
                    .font(.pe(12, .semibold, relativeTo: .caption))
                    .foregroundStyle(Color.peTextMuted)
                if message.removed {
                    Text(message.body).font(.peBody).italic().foregroundStyle(Color.peTextMuted)
                } else if !message.body.isEmpty {
                    MessageText(markdown: message.body)
                }
                if !message.attachments.isEmpty {
                    VStack(alignment: .leading, spacing: 8) {
                        ForEach(message.attachments) { file in
                            AttachmentButton(attachment: file, isOpening: opening == file.id) { open(file) }
                        }
                    }
                }
                footer
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .background(isMine ? Color.brandTint : Color.peSurface, in: .rect(cornerRadius: 16))
            .overlay { if !isMine { RoundedRectangle(cornerRadius: 16).strokeBorder(Color.peBorder) } }
            if !isMine { Spacer(minLength: 40) }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Message from \(isMine ? "you" : senderName)")
    }

    private var footer: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 12) { footerItems }
            VStack(alignment: .leading, spacing: 4) { footerItems }
        }
        .font(.peCaption)
        .foregroundStyle(Color.peTextMuted)
    }

    @ViewBuilder
    private var footerItems: some View {
        Text(message.createdAt.messageTime())
        if canLike {
            Button(action: like) {
                Label(message.likeCount > 0 ? "\(message.likeCount)" : "Like", systemImage: message.likedByMe ? "heart.fill" : "heart")
                    .opacity(isLiking ? 0.4 : 1)
                    .frame(minWidth: 44, minHeight: 44)
                    .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .foregroundStyle(message.likedByMe ? Color.peDanger : Color.peTextMuted)
            .accessibilityLabel(message.likedByMe ? "Unlike" : "Like")
            .accessibilityValue(message.likeCount == 1 ? "1 like" : "\(message.likeCount) likes")
            .accessibilityAddTraits(message.likedByMe ? .isSelected : [])
        } else if message.likeCount > 0 {
            Label("\(message.likeCount)", systemImage: "heart.fill")
                .accessibilityLabel(message.likeCount == 1 ? "1 like" : "\(message.likeCount) likes")
        }
        if canReport {
            Button(action: report) {
                Label("Report", systemImage: "flag").frame(minHeight: 44).contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityHint("Tells Product Exit about this message")
        } else if !isMine, message.reportedByMe {
            Text("Reported")
        }
    }
}

/// A message's markdown, drawn block by block. Links open in Safari, which is what `openURL` does with them.
struct MessageText: View {
    let blocks: [LegalText.Block]

    init(markdown: String) { blocks = MessageMarkdown.blocks(markdown) }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ForEach(blocks) { block in
                if block.isQuote {
                    content(block)
                        .padding(.leading, 10)
                        .overlay(alignment: .leading) { Rectangle().fill(Color.peBorderStrong).frame(width: 3) }
                } else {
                    content(block)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder
    private func content(_ block: LegalText.Block) -> some View {
        switch block.kind {
        case .heading(_, let text):
            prose(text, weight: .bold).accessibilityAddTraits(.isHeader)
        case .paragraph(let text):
            prose(text)
        case .listItem(let marker, let depth, let text):
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(marker ?? "•").opacity(marker == nil ? 0 : 1).accessibilityHidden(marker == nil || marker == "•")
                prose(text)
            }
            .font(.peBody)
            .padding(.leading, CGFloat(min(depth, 3)) * 16)
        case .code(let text):
            Text(text).font(.peMono(14)).padding(8).frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.peInset, in: .rect(cornerRadius: 8))
        case .table(let table):
            VStack(alignment: .leading, spacing: 4) {
                ForEach(Array(([table.header] + table.rows).enumerated()), id: \.offset) { _, row in
                    prose(row.reduce(AttributedString()) { $0 + ($0.characters.isEmpty ? "" : " · ") + $1 })
                }
            }
        case .rule:
            Hairline()
        }
    }

    private func prose(_ text: AttributedString, weight: BrandFonts.Weight = .regular) -> some View {
        var styled = text
        styled.font = .pe(16, weight)
        for run in text.runs {
            let intent = run.inlinePresentationIntent ?? []
            if intent.contains(.stronglyEmphasized) { styled[run.range].font = .pe(16, .bold) }
            if intent.contains(.emphasized) { styled[run.range].font = (intent.contains(.stronglyEmphasized) ? Font.pe(16, .bold) : .pe(16, weight)).italic() }
            if intent.contains(.code) { styled[run.range].font = .peMono(15) }
            if intent.contains(.strikethrough) { styled[run.range].strikethroughStyle = .single }
            if run.link != nil {
                styled[run.range].foregroundColor = .brand
                styled[run.range].underlineStyle = .single
            }
        }
        return Text(styled)
            .foregroundStyle(Color.peInk)
            .fixedSize(horizontal: false, vertical: true)
            .textSelection(.enabled)
    }
}

/// A file in a message: a picture for images, a row with its name for everything else.
private struct AttachmentButton: View {
    let attachment: MessageAttachment
    let isOpening: Bool
    let open: () -> Void

    var body: some View {
        Button(action: open) {
            Group {
                if attachment.isImage {
                    AttachmentThumbnail(attachment: attachment)
                } else {
                    HStack(spacing: 8) {
                        Image(systemName: attachment.opening == .preview ? "doc.richtext" : "arrow.down.doc")
                            .foregroundStyle(Color.peTextMuted)
                        Text(attachment.filename).font(.pe(15, .medium)).lineLimit(2).foregroundStyle(Color.peInk)
                        Text(MessageAttachment.size(attachment.sizeBytes)).font(.peCaption).foregroundStyle(Color.peTextMuted)
                    }
                    .padding(.horizontal, 12)
                    .frame(minHeight: 44)
                    .background(Color.peSurface, in: .rect(cornerRadius: 10))
                    .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peBorder) }
                }
            }
            .overlay { if isOpening { ProgressView() } }
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(attachment.accessibilityLabel)
        .accessibilityValue(isOpening ? "Opening" : "")
    }
}

/// The picture, fetched with the person's own sign-in, since only the two of them may see it.
private struct AttachmentThumbnail: View {
    let attachment: MessageAttachment
    @State private var image: CGImage?
    @State private var failed = false
    @Environment(SessionModel.self) private var session

    var body: some View {
        Group {
            if let image {
                Image(decorative: image, scale: 1).resizable().scaledToFill()
            } else {
                Text(failed ? "Couldn't load \(attachment.filename)" : "Loading…")
                    .font(.peCaption)
                    .foregroundStyle(Color.peTextMuted)
                    .padding(8)
            }
        }
        .frame(width: 200, height: 140)
        .clipShape(.rect(cornerRadius: 10))
        .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peBorder) }
        .task(id: attachment.id) {
            guard image == nil else { return }
            let data = try? await MessagesAPI(client: session.client).attachment(attachment.id)
            guard !Task.isCancelled else { return } // scrolled away: the next appearance tries again
            image = await Task.detached { data.flatMap(Self.thumbnail) }.value
            failed = image == nil
        }
    }

    private nonisolated static func thumbnail(_ data: Data) -> CGImage? {
        let options = [
            kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: 600,
        ] as CFDictionary
        guard let source = CGImageSourceCreateWithData(data as CFData, nil) else { return nil }
        return CGImageSourceCreateThumbnailAtIndex(source, 0, options)
    }
}
