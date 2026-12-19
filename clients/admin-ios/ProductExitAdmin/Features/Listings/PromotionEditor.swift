import AdminCore
import ProductExitKit
import SwiftUI

/// Features a listing for free, for as long as the rule says.
struct PromotionEditor: View {
    let client: APIClient
    let listing: StaffListingDetail
    let reload: Reload
    @State private var rule = PromotionRule.days
    @State private var days = "30"
    @State private var lastDay = Date.now.addingTimeInterval(30 * 86_400)
    @State private var note = ""
    @State private var endsEarlyAccess = true

    private var dayCount: Int? { FormParsing.wholeNumber(days).flatMap { (1...3650).contains($0) ? $0 : nil } }

    var body: some View {
        let inEarlyAccess = listing.isInEarlyAccess()
        EditorScreen(
            title: "Feature listing", saveTitle: "Feature", isDirty: !note.isEmpty, savesUnchanged: true, canSave: (rule != .days || dayCount != nil) && note.count <= 500,
            save: {
                try await ListingActionsAPI.setPromotion(client, id: listing.id, PromotionInput(
                    rule: rule, days: dayCount ?? 0, lastDay: lastDay, note: note.trimmingCharacters(in: .whitespacesAndNewlines),
                    endsEarlyAccess: inEarlyAccess && endsEarlyAccess
                ))
            },
            reload: reload
        ) {
            Text(listing.name).headingStyle().foregroundStyle(Color.peInk)
            if listing.promotion?.active == true { Notice("This replaces the promotion that is running now.", tone: .warning) }
            Choices(label: "How long", options: PromotionRule.allCases.map { .init(value: $0, title: $0.title) }, selection: $rule)
            switch rule {
            case .days:
                InputField(label: "Number of days", text: $days, help: dayCount == nil ? "A whole number from 1 to 3650." : nil, keyboard: .numberPad)
            case .date:
                DatePicker("Last day (UTC)", selection: $lastDay, in: Date.now..., displayedComponents: .date)
            case .untilSold, .untilRemoved, .unknown:
                EmptyView()
            }
            InputField(label: "Note", text: $note, limit: 500, lines: 2)
            if inEarlyAccess { Toggle("Also end early access now", isOn: $endsEarlyAccess).tint(.brandFill) }
            Secondary("Deals opened while it runs carry no success fee.")
        }
    }
}
