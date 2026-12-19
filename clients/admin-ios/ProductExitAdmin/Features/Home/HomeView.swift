import AdminCore
import ProductExitKit
import SwiftUI

/// What is waiting for staff. The pattern to copy for a new screen.
struct HomeView: View {
    @State private var loader: Loader<StaffResult<StaffQueues>>

    init(client: APIClient) {
        _loader = State(initialValue: Loader {
            try await .from { try await client.get(StaffQueues.path) }
        })
    }

    var body: some View {
        NavigationStack {
            LoadableView(loader.state, retry: loader.load) { result in
                switch result {
                case .allowed(let queues): QueueList(queues: queues)
                case .twoFactorRequired: TwoFactorRequiredView(retry: loader.load)
                }
            }
            .refreshable {
                // In its own task: loading replaces the error screen, and SwiftUI cancels a refresh when the view
                // that started it goes away.
                await Task { await loader.load() }.value
            }
            .safeAreaInset(edge: .bottom) {
                if let error = loader.reloadError { ReloadErrorBanner(message: error) }
            }
            .brandHeader(suffix: "Admin")
        }
        .task { await loader.loadIfNeeded() }
    }
}

private struct QueueList: View {
    let queues: StaffQueues
    /// Grows with the text size, so large text gets one column.
    @ScaledMetric private var tileWidth = 150.0

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 28) {
                PageTitle("Home", subtitle: "What's waiting for you.")
                VStack(alignment: .leading, spacing: 6) {
                    Text("Needs attention").headingStyle().foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                    if queues.isAllClear {
                        Label("Nothing is waiting. Every queue is clear.", systemImage: "checkmark.circle.fill")
                            .font(.peBody)
                            .foregroundStyle(Color.peSuccess)
                    }
                }
                LazyVGrid(columns: [GridItem(.adaptive(minimum: tileWidth), spacing: 12)], spacing: 12) {
                    ForEach(queues.waiting + queues.clear) { QueueTile(queue: $0, count: queues[$0]) }
                }
                .padding(.top, -12)
            }
            .padding(20)
            .padding(.top, 12)
        }
    }
}

private struct QueueTile: View {
    let queue: StaffQueue
    let count: Int

    var body: some View {
        let isWaiting = count > 0
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline) {
                Text(count, format: .number)
                    .displayStyle(34)
                    .foregroundStyle(isWaiting ? Color.peDanger : Color.peTextMuted)
                Spacer()
                Image(systemName: queue.systemImage)
                    .foregroundStyle(isWaiting ? Color.peDanger : Color.peTextMuted)
                    .accessibilityHidden(true)
            }
            Text(queue.title)
                .font(.pe(14, .medium, relativeTo: .subheadline))
                .foregroundStyle(Color.peTextSecondary)
                .multilineTextAlignment(.leading)
            Spacer(minLength: 0)
        }
        .padding(16)
        .frame(maxWidth: .infinity, minHeight: 112, alignment: .topLeading)
        .background(isWaiting ? Color.peDangerTint : Color.peSurface, in: .rect(cornerRadius: 16))
        .overlay { RoundedRectangle(cornerRadius: 16).strokeBorder(isWaiting ? Color.peDangerBorder : Color.peBorder) }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(queue.title)
        .accessibilityValue(count.formatted())
    }
}
