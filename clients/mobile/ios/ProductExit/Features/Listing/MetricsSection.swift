import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The headline figures, each saying whether Product Exit verified it.
struct MetricsGridView: View {
    let grid: ListingSections.MetricsGrid
    /// Grows with the text size, so large text gets one column.
    @ScaledMetric private var columnWidth = 150.0

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let source = grid.verifiedBy { SourceLine(text: source, isCurrent: grid.isCurrent) }
            FilledGrid(minimumWidth: columnWidth, spacing: 1) {
                ForEach(grid.figures) { figure in
                    VStack(alignment: .leading, spacing: 4) {
                        Text(figure.label).font(.peSmall).foregroundStyle(Color.peTextMuted).fixedSize(horizontal: false, vertical: true)
                        Text(figure.value)
                            .font(.peMono(24, relativeTo: .title2))
                            .foregroundStyle(Color.peInk)
                            .lineLimit(1)
                            .minimumScaleFactor(0.6)
                        if figure.selfReported {
                            Text("Self-reported").font(.pe(12, .medium, relativeTo: .caption)).foregroundStyle(Color.orange)
                        }
                    }
                    .padding(16)
                    .frame(maxWidth: .infinity, minHeight: 96, maxHeight: .infinity, alignment: .topLeading)
                    .background(Color.peSurface)
                    .accessibilityElement(children: .combine)
                }
            }
            .background(Color.peBorder)
            .clipShape(.rect(cornerRadius: 16))
            .overlay { RoundedRectangle(cornerRadius: 16).strokeBorder(Color.peBorder) }
        }
    }
}

/// As many equal columns as fit. The cells of a row share its height and a short last row fills the width, so the
/// background shows only as the lines between them.
private struct FilledGrid: Layout {
    let minimumWidth: CGFloat
    let spacing: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let width = proposal.width.map { $0.isFinite ? $0 : minimumWidth * 2 } ?? minimumWidth * 2
        let frames = frames(width: width, subviews: subviews)
        return CGSize(width: width, height: frames.last?.maxY ?? 0)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        for (subview, frame) in zip(subviews, frames(width: bounds.width, subviews: subviews)) {
            subview.place(
                at: CGPoint(x: bounds.minX + frame.minX, y: bounds.minY + frame.minY), proposal: ProposedViewSize(frame.size)
            )
        }
    }

    private func frames(width: CGFloat, subviews: Subviews) -> [CGRect] {
        let columns = max(1, Int((width + spacing) / (minimumWidth + spacing)))
        var frames: [CGRect] = []
        var y: CGFloat = 0
        for start in stride(from: 0, to: subviews.count, by: columns) {
            let row = subviews[start ..< min(start + columns, subviews.count)]
            let cell = (width - spacing * CGFloat(row.count - 1)) / CGFloat(row.count)
            let height = row.map { $0.sizeThatFits(ProposedViewSize(width: cell, height: nil)).height }.max() ?? 0
            for index in 0 ..< row.count {
                frames.append(CGRect(x: CGFloat(index) * (cell + spacing), y: y, width: cell, height: height))
            }
            y += height + spacing
        }
        return frames
    }
}

/// Ratios worked out the same way on every listing. A metric without enough data is absent, never zero.
struct SaaSMetricsView: View {
    let figures: [ListingSections.SaaSFigure]
    @State private var explained: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            SectionTitle("Metrics")
            Text("Computed the same way on every listing. Tap a name for how.")
                .font(.peSmall)
                .foregroundStyle(Color.peTextSecondary)
            ForEach(Array(figures.enumerated()), id: \.element.id) { index, figure in
                if index > 0 { Hairline() }
                AdaptiveRow {
                    Button { explained = explained == figure.id ? nil : figure.id } label: {
                        Text(figure.label)
                            .font(.peBody)
                            .foregroundStyle(Color.peInk)
                            .underline(pattern: .dot)
                            .multilineTextAlignment(.leading)
                            .frame(minHeight: 44, alignment: .leading)
                            .contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                    .popover(isPresented: Binding { explained == figure.id } set: { if !$0 { explained = nil } }) {
                        Text(figure.definition)
                            .font(.peSmall)
                            .padding()
                            .frame(idealWidth: 300)
                            .fixedSize(horizontal: false, vertical: true)
                            .presentationCompactAdaptation(.popover)
                    }
                    .accessibilityLabel("\(figure.label), \(figure.value), \(figure.sourceLabel)")
                    .accessibilityHint("\(figure.definition) \(figure.sourceHelp)")
                    Spacer(minLength: 8)
                    VStack(alignment: .trailing, spacing: 4) {
                        Text(figure.value).font(.peMono(18, .medium)).foregroundStyle(Color.peInk)
                        Badge(figure.sourceLabel, tone: figure.source.tone)
                    }
                    .accessibilityHidden(true)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}

private extension ListingDetail.SaaSMetric.Source {
    var tone: Badge.Tone {
        switch self {
        case .verified: .brand
        case .partial: .amber
        case .selfReported, .unknown: .neutral
        }
    }
}

/// Monthly visitors and pageviews from the seller's analytics, newest first.
struct TrafficView: View {
    let traffic: ListingSections.Traffic

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            SectionTitle("Traffic")
            SourceLine(text: traffic.verifiedBy, isCurrent: traffic.isCurrent)
            FlowLayout(spacing: 20) {
                ForEach(traffic.facts) { fact in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(fact.label).font(.peSmall).foregroundStyle(Color.peTextMuted)
                        Text(fact.value).font(.peMono(22, relativeTo: .title3)).foregroundStyle(Color.peInk)
                    }
                    .accessibilityElement(children: .combine)
                }
            }
            VStack(spacing: 8) {
                ForEach(traffic.months) { month in
                    AdaptiveRow(spacing: 10) {
                        Text(month.label).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                            .frame(minWidth: 120, alignment: .leading)
                        GeometryReader { space in
                            Capsule().fill(Color.brand).frame(width: max(4, space.size.width * 0.8 * month.share), height: 8)
                                .frame(maxHeight: .infinity)
                        }
                        .frame(height: 16)
                        .accessibilityHidden(true)
                        Text(month.visitors).font(.peMono(14)).foregroundStyle(Color.peInk)
                    }
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel("\(month.label): \(month.visitors) visitors, \(month.pageviews) pageviews")
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}
