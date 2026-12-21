import Foundation

/// Numbers written as the website's JavaScript writes them.
enum JSNumber {
    /// `x.toFixed(digits)`: the exact value the double holds, rounded to `digits` places with a tie going up (away from
    /// zero), where `%.1f` would round it to even. 2.25 is "2.3"; 0.15, which is held as 0.1499…, is "0.1".
    static func fixed(_ x: Double, digits: Int) -> String {
        guard x.isFinite else { return String(x) }
        // Enough places to hold any double below 10^15 exactly up to the first digit dropped, and to tell a tie.
        let exact = String(format: "%.60f", abs(x))
        let parts = exact.split(separator: ".", maxSplits: 1)
        var number = Array(parts[0] + parts[1].prefix(digits)).map { Int(String($0))! }
        let rest = parts[1].dropFirst(digits)
        if let first = rest.first, first >= "5" {
            var index = number.count - 1
            while index >= 0 {
                if number[index] == 9 { number[index] = 0; index -= 1 } else { number[index] += 1; break }
            }
            if index < 0 { number.insert(1, at: 0) }
        }
        let text = number.map(String.init).joined()
        let whole = String(text.dropLast(digits)).isEmpty ? "0" : String(text.dropLast(digits))
        let shown = digits == 0 ? whole : "\(whole).\(text.suffix(digits))"
        let isZero = number.allSatisfy { $0 == 0 }
        return x < 0 && !isZero ? "-\(shown)" : shown
    }

    /// `Math.round(x)`: a tie goes up.
    static func round(_ x: Double) -> Int { Int((x + 0.5).rounded(.down)) }
}
