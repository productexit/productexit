import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Who they have blocked, each with a way to unblock them.
struct BlockedPeopleView: View {
    @State private var blocked: BlockedPeople
    @AccessibilityFocusState private var isOnResult: Bool

    init(session: SessionModel) { _blocked = State(initialValue: BlockedPeople(session: session)) }

    var body: some View {
        VStack(spacing: 0) {
            messages
            LoadableView(
                list: blocked.state,
                // Stage 2 puts BlockAction on conversations and profiles: say so here then.
                empty: EmptyMessage(
                    title: "You haven't blocked anyone",
                    message: "To block someone, open their profile, or a conversation with them on the website, and choose Block.",
                    systemImage: "hand.raised"
                ),
                retry: blocked.load
            ) { people in
                List {
                    Section {
                        ForEach(people) { person in
                            BlockedPersonRow(person: person, isWorking: blocked.working.contains(person.id)) { unblock(person) }
                        }
                    } footer: {
                        Text("You and anyone you block can't start new contact with each other.").font(.peSmall)
                    }
                }
                .accountList()
            }
            .refreshable { await blocked.load() }
        }
        .background(Color.pePage.ignoresSafeArea())
        .navigationTitle("Blocked people")
        .navigationBarTitleDisplayMode(.inline)
        .task { await blocked.load() }
    }

    /// Above the list, so that they also show when the last person has gone from it.
    @ViewBuilder
    private var messages: some View {
        if blocked.result != nil || blocked.notice != nil || blocked.reloadError != nil {
            VStack(alignment: .leading, spacing: 12) {
                if let result = blocked.result { SuccessLabel(result).accessibilityFocused($isOnResult) }
                if let notice = blocked.notice { NoticeView(text: notice) }
                if let error = blocked.reloadError { ProblemText("This may be out of date. \(error)") }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 20)
            .padding(.vertical, 12)
        }
    }

    private func unblock(_ person: BlockedPerson) {
        Task {
            guard await blocked.unblock(person) else { return announce(blocked.notice) }
            // The row VoiceOver was on has gone, so the result takes over. While the question closes it would be dropped.
            try? await Task.sleep(for: .milliseconds(600))
            isOnResult = true
        }
    }
}

private struct BlockedPersonRow: View {
    let person: BlockedPerson
    let isWorking: Bool
    let unblock: () -> Void
    @State private var isAsking = false
    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        // Side by side there would be no room for large text.
        let layout = textSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(spacing: 12))
        layout {
            HStack(spacing: 12) {
                ProfileAvatar(name: person.displayName, photo: person.avatarUrl, size: 40)
                VStack(alignment: .leading, spacing: 2) {
                    Text(person.displayName).foregroundStyle(Color.peInk)
                    Text("Blocked \(person.createdAt.formatted(date: .abbreviated, time: .omitted))")
                        .font(.peSmall)
                        .foregroundStyle(Color.peTextSecondary)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            button
        }
        .padding(.vertical, 4)
    }

    private var button: some View {
        Button { if !isWorking { isAsking = true } } label: {
            Text(BlockChange.unblock.verb)
                .font(.pe(16, .semibold))
                .opacity(isWorking ? 0 : 1)
                .overlay { if isWorking { ProgressView() } }
                .frame(minWidth: 44, minHeight: 44)
                .contentShape(.rect)
        }
        .buttonStyle(.borderless) // or the whole row would be the button
        .foregroundStyle(Color.brand)
        .accessibilityLabel("Unblock \(person.displayName)")
        .accessibilityValue(isWorking ? "In progress" : "")
        .confirmationDialog(BlockChange.unblock.question(person.displayName), isPresented: $isAsking, titleVisibility: .visible) {
            Button(BlockChange.unblock.verb, action: unblock)
            Button("Cancel", role: .cancel) {}
        } message: {
            Text(BlockChange.unblock.explanation)
        }
    }
}
