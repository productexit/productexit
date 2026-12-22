import SwiftUI

// MARK: Cards

extension View {
    /// The web's card: white, a hairline border, no shadow.
    public func card(padding: CGFloat = 20) -> some View {
        self.padding(padding)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.peSurface, in: .rect(cornerRadius: 16))
            .overlay { RoundedRectangle(cornerRadius: 16).strokeBorder(Color.peBorder) }
            .contentShape(.rect(cornerRadius: 16))
    }
}

public struct Hairline: View {
    public init() {}
    public var body: some View { Rectangle().fill(Color.peBorder).frame(height: 1).accessibilityHidden(true) }
}

// MARK: Badges

/// A small label on a tint.
public struct Badge: View {
    public enum Tone: Sendable { case brand, orange, amber, green, ink, neutral }

    private let text: String
    private let tone: Tone
    private let systemImage: String?

    public init(_ text: String, tone: Tone = .neutral, systemImage: String? = nil) {
        self.text = text
        self.tone = tone
        self.systemImage = systemImage
    }

    public var body: some View {
        HStack(spacing: 4) {
            if let systemImage { Image(systemName: systemImage).imageScale(.small).accessibilityHidden(true) }
            Text(text)
        }
        .font(.pe(12, .semibold, relativeTo: .caption))
        .foregroundStyle(colors.text)
        .padding(.horizontal, 9)
        .padding(.vertical, 3)
        .background(colors.fill, in: .rect(cornerRadius: tone == .ink ? 5 : 20))
    }

    private var colors: (text: Color, fill: Color) {
        switch tone {
        case .brand: (Color(light: 0x4C22C9, dark: 0xD4C9FF), Color(light: 0xF4F1FF, dark: 0x33275E))
        case .orange: (Color(light: 0xC2410C, dark: 0xFDBA74), Color(light: 0xFFF7ED, dark: 0x3D2517))
        case .amber: (Color(light: 0x92400E, dark: 0xFCD34D), Color(light: 0xFFFBEB, dark: 0x3A2E12))
        case .green: (Color(light: 0x047857, dark: 0x6EE7B7), Color(light: 0xECFDF5, dark: 0x12332A))
        case .ink: (Color(light: 0xFFFFFF, dark: 0x16141F), Color(light: 0x16141F, dark: 0xF4F1FF))
        case .neutral: (Color(light: 0x475569, dark: 0xB4B0C2), Color(light: 0xF1F5F9, dark: 0x2E2A3B))
        }
    }
}

/// A technology: small, monospaced, outlined.
public struct Tag: View {
    private let text: String

    public init(_ text: String) { self.text = text }

    public var body: some View {
        Text(text)
            .font(.peMono(12, relativeTo: .caption))
            .foregroundStyle(Color.peTextSecondary)
            .padding(.horizontal, 8)
            .padding(.vertical, 3)
            .overlay { RoundedRectangle(cornerRadius: 6).strokeBorder(Color.peBorder) }
    }
}

/// A person's initials.
public struct InitialsAvatar: View {
    private let name: String
    @ScaledMetric private var size: CGFloat

    public init(_ name: String, size: CGFloat = 56) {
        self.name = name
        _size = ScaledMetric(wrappedValue: size)
    }

    public var body: some View {
        Text(name.split(separator: " ").prefix(2).map { $0.prefix(1) }.joined().uppercased())
            .font(.custom("PEInter-Bold", fixedSize: size * 0.36))
            .foregroundStyle(Color(light: 0x4C22C9, dark: 0xD4C9FF))
            .frame(width: size, height: size)
            .background(Color(light: 0xF4F1FF, dark: 0x33275E), in: .circle)
            .accessibilityHidden(true)
    }
}

// MARK: Layout

/// Lays its children out in rows, starting a new one when the width runs out.
public struct FlowLayout: Layout {
    private let spacing: CGFloat

    public init(spacing: CGFloat = 6) { self.spacing = spacing }

    public func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        arrange(subviews, width: proposal.width ?? .infinity).size
    }

    public func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        for (view, frame) in zip(subviews, arrange(subviews, width: bounds.width).frames) {
            view.place(
                at: CGPoint(x: bounds.minX + frame.minX, y: bounds.minY + frame.minY),
                proposal: ProposedViewSize(frame.size)
            )
        }
    }

    private func arrange(_ subviews: Subviews, width: CGFloat) -> (frames: [CGRect], size: CGSize) {
        var frames: [CGRect] = []
        var x: CGFloat = 0, y: CGFloat = 0, rowHeight: CGFloat = 0, widest: CGFloat = 0
        for view in subviews {
            let size = view.sizeThatFits(ProposedViewSize(width: width.isFinite ? width : nil, height: nil))
            if x > 0, x + size.width > width {
                x = 0
                y += rowHeight + spacing
                rowHeight = 0
            }
            frames.append(CGRect(origin: CGPoint(x: x, y: y), size: size))
            x += size.width + spacing
            rowHeight = max(rowHeight, size.height)
            widest = max(widest, x - spacing)
        }
        return (frames, CGSize(width: widest, height: y + rowHeight))
    }
}

/// The bar at the top of a tab's first screen: the logo, as on the website.
public struct BrandHeader<Trailing: View>: View {
    private let suffix: String?
    private let trailing: Trailing

    public init(suffix: String? = nil, @ViewBuilder trailing: () -> Trailing = { EmptyView() }) {
        self.suffix = suffix
        self.trailing = trailing()
    }

    public var body: some View {
        VStack(spacing: 0) {
            HStack {
                LogoView(suffix: suffix)
                Spacer(minLength: 12)
                trailing
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 8)
            .frame(minHeight: 52)
            Hairline()
        }
        .background(Color.peSurface.ignoresSafeArea(edges: .top))
    }
}

extension View {
    /// Puts the brand header above a tab's first screen, in place of the navigation bar.
    public func brandHeader(suffix: String? = nil) -> some View { brandHeader(suffix: suffix) { EmptyView() } }

    /// With something at its far end, such as a button.
    public func brandHeader(suffix: String? = nil, @ViewBuilder trailing: () -> some View) -> some View {
        let header = BrandHeader(suffix: suffix, trailing: trailing)
        return safeAreaInset(edge: .top, spacing: 0) { header }
            .background(Color.pePage.ignoresSafeArea())
            #if os(iOS)
            .toolbar(.hidden, for: .navigationBar)
            #endif
    }
}

// MARK: Buttons

/// `primary` is violet, `ink` near-black, `outline` a quieter second choice.
public struct BrandButtonStyle: ButtonStyle {
    public enum Kind: Sendable { case primary, ink, outline, danger }

    private let kind: Kind
    @Environment(\.isEnabled) private var isEnabled

    public init(_ kind: Kind = .primary) { self.kind = kind }

    public func makeBody(configuration: Configuration) -> some View {
        let shape = RoundedRectangle(cornerRadius: 10)
        configuration.label
            .font(.pe(16, .semibold))
            .multilineTextAlignment(.center)
            .foregroundStyle(text)
            .padding(.horizontal, 16)
            .padding(.vertical, 12)
            .frame(maxWidth: .infinity, minHeight: 50)
            .background(fill(pressed: configuration.isPressed), in: shape)
            .overlay { if kind == .outline || kind == .danger { shape.strokeBorder(Color.peBorderStrong) } }
            .contentShape(shape)
            .opacity(isEnabled ? 1 : 0.6)
            .modifier(PressEffect(isPressed: configuration.isPressed))
    }

    private var text: Color {
        switch kind {
        case .primary: .white
        case .ink: Color(light: 0xFFFFFF, dark: 0x16141F)
        case .outline: .peInk
        case .danger: .peDanger
        }
    }

    private func fill(pressed: Bool) -> Color {
        switch kind {
        case .primary: pressed ? Color(light: 0x3D1BA3, dark: 0x3D1BA3) : .brandPressed
        case .ink: Color(light: 0x16141F, dark: 0xF4F1FF)
        case .outline, .danger: pressed ? .peInset : .peSurface
        }
    }
}

extension ButtonStyle where Self == BrandButtonStyle {
    /// The main action on a screen: full width and at least 50 points tall.
    public static var brand: BrandButtonStyle { BrandButtonStyle() }
    public static func brand(_ kind: BrandButtonStyle.Kind) -> BrandButtonStyle { BrandButtonStyle(kind) }
}

/// For a whole card that is a button.
public struct CardButtonStyle: ButtonStyle {
    public init() {}

    public func makeBody(configuration: Configuration) -> some View {
        configuration.label.modifier(PressEffect(isPressed: configuration.isPressed))
    }
}

extension ButtonStyle where Self == CardButtonStyle {
    public static var card: CardButtonStyle { CardButtonStyle() }
}

/// Dips when pressed and springs back, as the web's buttons do.
private struct PressEffect: ViewModifier {
    let isPressed: Bool
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    func body(content: Content) -> some View {
        content
            .scaleEffect(isPressed && !reduceMotion ? 0.975 : 1)
            .opacity(isPressed && reduceMotion ? 0.7 : 1)
            .animation(.spring(duration: 0.25, bounce: 0.25), value: isPressed)
    }
}

// MARK: Loading

/// The shape of a card, while cards load.
public struct SkeletonCard: View {
    @State private var isDim = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    public init() {}

    public var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            bar(width: 96, height: 12)
            bar(width: 170, height: 26)
            bar(width: nil, height: 14)
            RoundedRectangle(cornerRadius: 12).fill(Color.peInset).frame(height: 64)
            bar(width: 130, height: 30)
        }
        .card()
        .opacity(isDim ? 0.55 : 1)
        .onAppear {
            guard !reduceMotion else { return }
            withAnimation(.easeInOut(duration: 0.9).repeatForever()) { isDim = true }
        }
        .accessibilityHidden(true)
    }

    private func bar(width: CGFloat?, height: CGFloat) -> some View {
        RoundedRectangle(cornerRadius: 5).fill(Color.peBorder)
            .frame(maxWidth: width ?? .infinity).frame(height: height)
    }
}
