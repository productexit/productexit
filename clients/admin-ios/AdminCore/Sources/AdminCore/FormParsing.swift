import ProductExitKit

/// Reads numbers people type, exactly or not at all: "2,5" is refused, not read as 25.
public enum FormParsing {
    /// "1,000.50" as minor units of `currency`. A leading $ is allowed.
    public static func cents(_ text: String, currency: String) -> Int64? {
        var text = text.trimmingSpaces
        if text.hasPrefix("$") { text.removeFirst() }
        return scaled(text, digits: Money.fractionDigits(currency.uppercased()))
    }

    /// "12.5" percent as 1250.
    public static func basisPoints(_ text: String, max: Int = 10_000) -> Int? {
        var text = text.trimmingSpaces
        if text.hasSuffix("%") { text.removeLast() }
        return scaled(text.trimmingSpaces, digits: 2).flatMap { $0 <= max ? Int($0) : nil }
    }

    public static func wholeNumber(_ text: String) -> Int? { scaled(text.trimmingSpaces, digits: 0).flatMap(Int.init(exactly:)) }

    /// For filling in a field: "1000.50".
    public static func text(cents: Int64, currency: String) -> String {
        let digits = Money.fractionDigits(currency.uppercased())
        return text(cents, digits: digits, trims: false)
    }

    public static func text(basisPoints: Int) -> String { text(Int64(basisPoints), digits: 2, trims: true) }

    private static func text(_ value: Int64, digits: Int, trims: Bool) -> String {
        let all = String(value.magnitude)
        let padded = String(repeating: "0", count: max(0, digits + 1 - all.count)) + all
        var fraction = String(padded.suffix(digits))
        if fraction.allSatisfy({ $0 == "0" }) { fraction = "" }
        while trims, fraction.hasSuffix("0") { fraction.removeLast() }
        return (value < 0 ? "-" : "") + padded.dropLast(digits) + (fraction.isEmpty ? "" : "." + fraction)
    }

    private static func scaled(_ text: String, digits: Int) -> Int64? {
        let parts = text.split(separator: ".", maxSplits: 1, omittingEmptySubsequences: false)
        let groups = parts[0].split(separator: ",", omittingEmptySubsequences: false)
        let isGrouped = groups.count == 1 || ((1...3).contains(groups[0].count) && groups.dropFirst().allSatisfy { $0.count == 3 })
        let whole = groups.joined()
        let fraction = parts.count == 2 ? String(parts[1]) : ""
        guard isGrouped, isNumber(whole), parts.count == 1 || isNumber(fraction), fraction.count <= digits else { return nil }
        return Int64(whole + fraction + String(repeating: "0", count: digits - fraction.count))
    }

    private static func isNumber(_ text: String) -> Bool { !text.isEmpty && text.allSatisfy { $0.isASCII && $0.isNumber } }
}

extension String {
    var trimmingSpaces: String {
        String(drop(while: \.isWhitespace).reversed().drop(while: \.isWhitespace).reversed())
    }
}
