import Charts
import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Monthly recurring revenue as bars, and, when the figures allow, its movement and the profit after stated costs.
/// Months a connector supplied are solid; the seller's own are hatched, so they differ by more than shade. VoiceOver
/// reads each view's summary, then each month.
struct MRRChartView: View {
    let chart: ListingSections.MRRChart
    /// Made when they ask for the file.
    let export: @MainActor () -> MetricsExport
    @State private var chosen = ListingSections.MRRChart.View.mrr

    private var view: ListingSections.MRRChart.View { chart.views.contains(chosen) ? chosen : .mrr }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            SectionTitle(chart.title)
            SourceLine(text: chart.verifiedBy, isCurrent: chart.isCurrent)
            if chart.views.count > 1 { picker }
            switch view {
            case .mrr: mrr
            case .movement: if let movement = chart.movement { MovementChart(movement: movement, chart: chart) }
            case .profit: if let profit = chart.profit { ProfitChart(profit: profit, chart: chart) }
            }
            if !chart.caveats.isEmpty { caveats }
            if chart.canExport { ExportButton(make: export) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }

    private var picker: some View {
        FlowLayout(spacing: 8) {
            ForEach(chart.views) { option in
                Button { chosen = option } label: {
                    Text(option.label)
                        .font(.pe(14, .medium, relativeTo: .subheadline))
                        .foregroundStyle(option == view ? Color.peSurface : Color.peInk)
                        .padding(.horizontal, 12)
                        .frame(minHeight: 44)
                        .background(option == view ? Color.peInk : Color.peSurface, in: .rect(cornerRadius: 10))
                        .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peBorderStrong) }
                        .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(option == view ? .isSelected : [])
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Chart view")
    }

    @ViewBuilder
    private var mrr: some View {
        let mixed = chart.points.contains { !$0.verified } && chart.points.contains(where: \.verified)
        bars
            .frame(height: 220)
            .accessibilityElement(children: .contain)
            .accessibilityLabel("MRR chart")
            .accessibilityValue(chart.summary)
        if mixed {
            HStack(spacing: 16) {
                Swatch(style: AnyShapeStyle(Color.brand), label: "Verified by the connected source")
                Swatch(style: AnyShapeStyle(Hatch.paint), label: "Self-reported")
            }
            .font(.peCaption)
            .accessibilityHidden(true) // each bar says which it is
        }
        Text(chart.summary).font(.peSmall).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            .accessibilityHidden(true) // the chart says it
        Text(chart.verifiedMonths).font(.peSmall).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
    }

    private var bars: some View {
        Chart(chart.points) { point in
            BarMark(x: .value("Month", point.spokenMonth), y: .value("MRR", Int(point.cents)))
                .foregroundStyle(point.verified ? AnyShapeStyle(Color.brand) : AnyShapeStyle(Hatch.paint))
                .cornerRadius(4)
                .accessibilityLabel(point.spokenMonth)
                .accessibilityValue("\(point.amount), \(point.verified ? "verified" : "self-reported")")
        }
        .monthAxis(chart.points.map { ($0.spokenMonth, $0.label) })
        .amountAxis(chart)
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

private struct MovementChart: View {
    let movement: ListingSections.MRRChart.Movement
    let chart: ListingSections.MRRChart
    private static let colors: KeyValuePairs<String, Color> = [
        "New": Color(red: 0x5B / 255, green: 0x2F / 255, blue: 0xE0 / 255), "Expansion": Color(red: 0x8F / 255, green: 0x77 / 255, blue: 0xF2 / 255),
        "Contraction": Color(red: 0xD9 / 255, green: 0x77 / 255, blue: 0x06 / 255), "Churned": Color(red: 0xB9 / 255, green: 0x1C / 255, blue: 0x1C / 255),
    ]

    var body: some View {
        Chart(movement.bars) { bar in
            BarMark(x: .value("Month", bar.spokenMonth), y: .value("MRR", Int(bar.cents)))
                .foregroundStyle(by: .value("Series", bar.series))
        }
        .chartForegroundStyleScale(Self.colors)
        .chartLegend(position: .bottom, alignment: .leading)
        .monthAxis(uniqueMonths(movement.bars))
        .amountAxis(chart)
        .frame(height: 240)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("MRR movement chart")
        .accessibilityValue(movement.summary)
        .accessibilityChildren { MonthList(months: movement.months) }
        Text(movement.summary).font(.peSmall).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            .accessibilityHidden(true)
    }
}

private struct ProfitChart: View {
    let profit: ListingSections.MRRChart.Profit
    let chart: ListingSections.MRRChart
    private static let colors: KeyValuePairs<String, Color> = [
        "Revenue": Color(red: 0x5B / 255, green: 0x2F / 255, blue: 0xE0 / 255), "Costs": Color(red: 0x94 / 255, green: 0xA3 / 255, blue: 0xB8 / 255),
        "Profit": Color(red: 0x04 / 255, green: 0x78 / 255, blue: 0x57 / 255),
    ]

    var body: some View {
        Chart(profit.bars) { bar in
            BarMark(x: .value("Month", bar.spokenMonth), y: .value("Amount", Int(bar.cents)))
                .foregroundStyle(by: .value("Series", bar.series))
                .position(by: .value("Series", bar.series))
        }
        .chartForegroundStyleScale(Self.colors)
        .chartLegend(position: .bottom, alignment: .leading)
        .monthAxis(uniqueMonths(profit.bars))
        .amountAxis(chart)
        .frame(height: 240)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Revenue, costs and profit chart")
        .accessibilityValue(profit.summary)
        .accessibilityChildren { MonthList(months: profit.months) }
        Text(profit.summary).font(.peSmall).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            .accessibilityHidden(true)
        Text(profit.note).font(.peSmall).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
    }
}

/// One element per month, for VoiceOver to swipe through.
private struct MonthList: View {
    let months: [ListingSections.MRRChart.Month]

    var body: some View {
        ForEach(months) { month in Text(month.spoken) }
    }
}

private func uniqueMonths(_ bars: [ListingSections.MRRChart.Bar]) -> [(String, String)] {
    var seen = Set<String>()
    return bars.filter { seen.insert($0.spokenMonth).inserted }.map { ($0.spokenMonth, $0.label) }
}

private extension View {
    /// Short month names under the bars, about six of them.
    func monthAxis(_ months: [(spoken: String, label: String)]) -> some View {
        let every = max(1, months.count / 6)
        let labels = Dictionary(months.enumerated().filter { $0.offset % every == 0 || $0.offset == months.count - 1 }.map { ($0.element.spoken, $0.element.label) }) { a, _ in a }
        return chartXAxis {
            AxisMarks { value in
                if let month = value.as(String.self), let label = labels[month] { AxisValueLabel { Text(label) } }
            }
        }
    }

    func amountAxis(_ chart: ListingSections.MRRChart) -> some View {
        chartYAxis {
            AxisMarks(position: .leading) { value in
                AxisGridLine()
                AxisValueLabel { if let cents = value.as(Int.self) { Text(chart.axisLabel(Int64(cents))) } }
            }
        }
    }
}

/// Diagonal stripes in the brand colour: a self-reported month.
private enum Hatch {
    @MainActor static let paint: ImagePaint = {
        let size = CGSize(width: 6, height: 6)
        let image = UIGraphicsImageRenderer(size: size).image { context in
            UIColor(Color.brand.opacity(0.3)).setFill()
            context.fill(CGRect(origin: .zero, size: size))
            let line = UIBezierPath()
            line.move(to: CGPoint(x: 0, y: 6))
            line.addLine(to: CGPoint(x: 6, y: 0))
            line.lineWidth = 1.5
            UIColor(Color.brand).setStroke()
            line.stroke()
        }
        return ImagePaint(image: Image(uiImage: image))
    }()
}

private struct Swatch: View {
    let style: AnyShapeStyle
    let label: String

    var body: some View {
        HStack(spacing: 6) {
            RoundedRectangle(cornerRadius: 2).fill(style).frame(width: 12, height: 12)
            Text(label).foregroundStyle(Color.peTextSecondary)
        }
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
