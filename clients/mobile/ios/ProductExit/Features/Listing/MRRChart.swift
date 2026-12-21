import Charts
import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Monthly recurring revenue as bars: months a connector supplied are solid, the seller's own are lighter. VoiceOver
/// reads the summary, then each month with its source.
struct MRRChartView: View {
    let chart: ListingSections.MRRChart
    /// Made when they ask for the file.
    let export: @MainActor () -> MetricsExport

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            SectionTitle(chart.title)
            SourceLine(text: chart.verifiedBy, isCurrent: chart.isCurrent)
            bars
                .frame(height: 220)
                .accessibilityElement(children: .contain)
                .accessibilityLabel("MRR chart")
                .accessibilityValue(chart.summary)
            Text(chart.summary).font(.peSmall).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
                .accessibilityHidden(true) // the chart says it
            Text(chart.verifiedMonths).font(.peSmall).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
            if !chart.caveats.isEmpty { caveats }
            if chart.canExport { ExportButton(make: export) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }

    private var bars: some View {
        let labelEvery = max(1, chart.points.count / 6)
        let labelled = Set(chart.points.enumerated().filter { $0.offset % labelEvery == 0 || $0.offset == chart.points.count - 1 }.map(\.element.spokenMonth))
        return Chart(chart.points) { point in
            BarMark(x: .value("Month", point.spokenMonth), y: .value("MRR", Int(point.cents)))
                .foregroundStyle(by: .value("Source", point.verified ? "Verified" : "Self-reported"))
                .cornerRadius(4)
                .accessibilityLabel(point.spokenMonth)
                .accessibilityValue("\(point.amount), \(point.verified ? "verified" : "self-reported")")
        }
        .chartForegroundStyleScale(["Verified": Color.brand, "Self-reported": Color.brand.opacity(0.35)])
        .chartLegend(chart.points.contains { !$0.verified } && chart.points.contains(where: \.verified) ? .visible : .hidden)
        .chartXAxis {
            AxisMarks { value in
                if let month = value.as(String.self), labelled.contains(month),
                   let point = chart.points.first(where: { $0.spokenMonth == month }) {
                    AxisValueLabel { Text(point.label) }
                }
            }
        }
        .chartYAxis {
            AxisMarks(position: .leading) { value in
                AxisGridLine()
                AxisValueLabel {
                    if let cents = value.as(Int.self) { Text(chart.axisLabel(Int64(cents))) }
                }
            }
        }
    }

    private var caveats: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("How to read these figures").font(.pe(14, .semibold, relativeTo: .subheadline)).foregroundStyle(Color.peInk)
            ForEach(chart.caveats, id: \.self) { caveat in
                Text(caveat).font(.peSmall).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.peInset, in: .rect(cornerRadius: 10))
        .accessibilityElement(children: .combine)
    }
}

/// Downloads every month as CSV, then offers it to save or send.
private struct ExportButton: View {
    let make: @MainActor () -> MetricsExport
    @State private var export: MetricsExport?

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Button {
                let export = export ?? make()
                self.export = export
                Task { await export.run() }
            } label: {
                ZStack {
                    Text("Export CSV").opacity(export?.isWorking == true ? 0 : 1)
                    if export?.isWorking == true { ProgressView() }
                }
            }
            .buttonStyle(.brand(.outline))
            .accessibilityLabel("Export CSV")
            .accessibilityValue(export?.isWorking == true ? "In progress" : "")
            .accessibilityHint("Every month of figures, to save or send")
            if let problem = export?.problem { ProblemText(problem) }
        }
        .sheet(isPresented: Binding { export?.file != nil } set: { if !$0 { export?.finished() } }) {
            if let file = export?.file {
                ShareSheet(item: file) { _ in export?.finished() }
            }
        }
        .onChange(of: export?.problem) { announce(export?.problem) }
    }
}
