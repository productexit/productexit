import SwiftUI

/// The key mark. Drawn from the web's `public/brand/mark.svg`; fill it with even-odd.
public struct LogoMark: Shape {
    public init() {}

    public func path(in rect: CGRect) -> Path {
        // The SVG's view box: 22 13 272 141.
        let scale = min(rect.width / 272, rect.height / 141)
        let x = rect.midX - 136 * scale, y = rect.midY - 70.5 * scale
        func p(_ px: CGFloat, _ py: CGFloat) -> CGPoint {
            CGPoint(x: x + (px - 22) * scale, y: y + (py - 13) * scale)
        }
        var path = Path()
        path.move(to: p(141.77, 120.30))
        path.addLine(to: p(287.80, 120.30))
        path.addLine(to: p(287.80, 71.50))
        path.addLine(to: p(272.10, 71.50))
        path.addLine(to: p(272.10, 99.00))
        path.addLine(to: p(258.40, 99.00))
        path.addLine(to: p(258.40, 76.00))
        path.addLine(to: p(243.70, 76.00))
        path.addLine(to: p(243.70, 99.00))
        path.addLine(to: p(230.20, 99.00))
        path.addLine(to: p(230.20, 71.50))
        path.addLine(to: p(214.80, 71.50))
        path.addLine(to: p(214.80, 105.20))
        path.addLine(to: p(149.47, 105.20))
        path.addCurve(to: p(116.07, 24.05), control1: p(160.81, 73.31), control2: p(146.20, 37.82))
        path.addCurve(to: p(35.27, 53.01), control1: p(85.94, 10.28), control2: p(50.61, 22.95))
        path.addCurve(to: p(57.97, 138.00), control1: p(19.94, 83.08), control2: p(29.87, 120.24))
        path.addCurve(to: p(141.77, 120.30), control1: p(86.07, 155.75), control2: p(122.71, 148.01))
        path.closeSubpath()
        path.move(to: p(70.10, 105.20))
        path.addLine(to: p(149.47, 105.20))
        path.addCurve(to: p(141.77, 120.30), control1: p(147.56, 110.56), control2: p(144.97, 115.64))
        path.addLine(to: p(55.40, 120.30))
        path.addLine(to: p(55.40, 77.70))
        path.addCurve(to: p(89.60, 43.50), control1: p(55.40, 58.81), control2: p(70.71, 43.50))
        path.addCurve(to: p(123.80, 77.70), control1: p(108.49, 43.50), control2: p(123.80, 58.81))
        path.addLine(to: p(123.80, 91.90))
        path.addLine(to: p(108.70, 91.90))
        path.addLine(to: p(108.70, 78.00))
        path.addCurve(to: p(89.40, 58.70), control1: p(108.70, 67.34), control2: p(100.06, 58.70))
        path.addCurve(to: p(70.10, 78.00), control1: p(78.74, 58.70), control2: p(70.10, 67.34))
        path.addLine(to: p(70.10, 105.20))
        path.closeSubpath()
        return path
    }
}

/// The mark and the name, side by side, as in the website's header.
public struct LogoView: View {
    private let suffix: String?
    @ScaledMetric(relativeTo: .headline) private var height = 24.0

    /// - Parameter suffix: which app this is, such as "Admin".
    public init(suffix: String? = nil) { self.suffix = suffix }

    public var body: some View {
        HStack(spacing: 10) {
            LogoMark()
                .fill(Color.peInk, style: FillStyle(eoFill: true))
                .frame(width: height * 272 / 141, height: height)
            Text("Product Exit").font(.pe(18, .bold, relativeTo: .headline)).tracking(-0.5).foregroundStyle(Color.peInk)
            if let suffix { Badge(suffix, tone: .ink) }
        }
        .lineLimit(1)
        .minimumScaleFactor(0.7)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(["Product Exit", suffix].compactMap(\.self).joined(separator: " "))
    }
}
