import ProductExitKit
import SwiftUI

/// Chooses one of many by searching, such as a country. Push it: choosing goes back.
struct SearchPicker<Item: Identifiable & Equatable>: View where Item.ID == String {
    struct Section: Identifiable {
        let title: String
        let items: [Item]
        var id: String { title }
    }

    let title: String
    let prompt: String
    let noMatches: String
    let selection: Item?
    let name: KeyPath<Item, String>
    /// What to list for what they typed. An item may be in more than one.
    let sections: (String) -> [Section]
    let select: (Item) -> Void

    @State private var text = ""
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        let sections = sections(text)
        ScrollViewReader { scroller in
            List(sections) { section in
                SwiftUI.Section(section.title) {
                    // With the section, as an item can be in two.
                    ForEach(section.items) { row($0).id("\(section.id) \($0.id)") }
                }
            }
            .listStyle(.plain)
            .overlay {
                if sections.isEmpty { MessageView(title: "No matches", message: noMatches, systemImage: "magnifyingglass") }
            }
            .onAppear {
                if let selection, let all = sections.last { scroller.scrollTo("\(all.id) \(selection.id)", anchor: .center) }
            }
        }
        .font(.peBody)
        .searchable(text: $text, placement: .navigationBarDrawer(displayMode: .always), prompt: prompt)
        .autocorrectionDisabled()
        .navigationTitle(title)
        .navigationBarTitleDisplayMode(.inline)
    }

    private func row(_ item: Item) -> some View {
        Button {
            select(item)
            dismiss()
        } label: {
            HStack {
                Text(item[keyPath: name]).foregroundStyle(Color.peInk).frame(maxWidth: .infinity, alignment: .leading)
                if item == selection {
                    Image(systemName: "checkmark").foregroundStyle(Color.brand).accessibilityHidden(true)
                }
            }
            .frame(minHeight: 32) // 44 and more with the row's own margins
            .contentShape(.rect)
        }
        .accessibilityAddTraits(item == selection ? .isSelected : [])
    }
}
