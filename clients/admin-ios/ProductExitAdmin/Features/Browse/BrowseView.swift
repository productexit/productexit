import AdminCore
import ProductExitKit
import SwiftUI

/// Every section of the portal, by group, with the ones this person pinned at the top.
struct BrowseView: View {
    let env: AdminEnvironment
    @State private var queues: Loader<StaffQueues>

    init(env: AdminEnvironment) {
        self.env = env
        _queues = State(initialValue: Loader { [client = env.client] in try await client.get(StaffQueues.path) })
    }

    var body: some View {
        ScreenScroll {
            PageTitle("Browse", subtitle: "Every part of the admin portal.")
            let pinned = env.pins.visible(to: env.role)
            if !pinned.isEmpty { group("Pinned", pinned) }
            ForEach(AdminSection.visible(to: env.role), id: \.group) { group($0.group.title, $0.sections) }
            Secondary("Touch and hold a section to pin it to the top.")
        }
        .refreshable { await queues.load() }
        .brandHeader(suffix: "Admin")
        .task { await queues.load() }
    }

    private func group(_ title: String, _ sections: [AdminSection]) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).headingStyle(16).foregroundStyle(Color.peTextSecondary).accessibilityAddTraits(.isHeader)
            VStack(spacing: 0) {
                ForEach(sections) { section in
                    if section != sections.first { Hairline().padding(.leading, 52) }
                    row(section)
                }
            }
            .background(Color.peSurface, in: .rect(cornerRadius: 16))
            .overlay { RoundedRectangle(cornerRadius: 16).strokeBorder(Color.peBorder) }
        }
    }

    private func row(_ section: AdminSection) -> some View {
        let isPinned = env.pins.sections.contains(section)
        let count = section.queue.flatMap { queues.state.value?[$0] } ?? 0
        let pinTitle = isPinned ? "Unpin" : "Pin to the top"
        return NavigationLink(value: AdminRoute.section(section)) {
            HStack(spacing: 12) {
                Image(systemName: section.systemImage).foregroundStyle(Color.brand).frame(width: 28).accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text(section.title).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                    Text(section.hint).font(.peSmall).foregroundStyle(Color.peTextMuted)
                }
                .multilineTextAlignment(.leading)
                Spacer(minLength: 8)
                if count > 0 {
                    Text(count, format: .number).font(.pe(13, .bold, relativeTo: .caption)).foregroundStyle(.white)
                        .padding(.horizontal, 8).padding(.vertical, 2)
                        .background(Color.countFill, in: .capsule)
                        .accessibilityLabel("\(count) waiting")
                }
                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 12)
            .frame(minHeight: 56)
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .combine)
        .accessibilityAction(named: pinTitle) { env.pins.toggle(section) }
        .contextMenu { Button(pinTitle, systemImage: isPinned ? "pin.slash" : "pin") { env.pins.toggle(section) } }
    }
}
