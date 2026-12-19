import Foundation

/// An amount in minor units ("cents") and its currency. Never a floating-point number.
public struct Money: Hashable, Sendable {
    public let cents: Int64
    /// ISO 4217, upper case.
    public let currency: String

    public init(cents: Int64, currency: String) {
        self.cents = cents
        self.currency = currency.uppercased()
    }

    /// Like the web's `formatMoney`: the currency decides how many digits are minor units, so 5000 JPY is ¥5,000.
    /// - Parameter trimZeroFraction: $64,000 instead of $64,000.00. Real cents still show.
    public func formatted(trimZeroFraction: Bool = false, locale: Locale = .current) -> String {
        let digits = Self.fractionDigits(currency)
        let unit = (0..<digits).reduce(Int64(1)) { value, _ in value * 10 }
        let amount = Decimal(
            sign: cents < 0 ? .minus : .plus, exponent: -digits, significand: Decimal(cents.magnitude)
        )
        let shown = trimZeroFraction && cents % unit == 0 ? 0 : digits
        return amount.formatted(
            .currency(code: currency).locale(locale).precision(.fractionLength(shown))
        )
    }

    /// For a converted price (`displayPriceCents`), which is never exact: "≈ €59,000".
    public func formattedApproximate(locale: Locale = .current) -> String {
        "≈ " + formatted(trimZeroFraction: true, locale: locale)
    }

    /// Minor-unit digits from ISO 4217, which is what the web's Intl uses. A table, so it can't vary with the OS.
    public static func fractionDigits(_ currency: String) -> Int {
        switch currency {
        case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "UYI", "VND", "VUV",
             "XAF", "XOF", "XPF": 0
        case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND": 3
        case "CLF", "UYW": 4
        default: 2
        }
    }
}
