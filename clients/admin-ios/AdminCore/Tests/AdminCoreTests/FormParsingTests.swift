import AdminCore
import Testing

struct FormParsingTests {
    @Test(arguments: [
        ("1,000.50", "USD", 100_050), ("19.99", "usd", 1999), ("$12.34", "USD", 1234), ("0", "USD", 0), ("7.5", "USD", 750),
        ("5000", "JPY", 5000), (" 42 ", "USD", 4200),
    ] as [(String, String, Int64)]) func cents(text: String, currency: String, expected: Int64) {
        #expect(FormParsing.cents(text, currency: currency) == expected)
    }

    @Test(arguments: ["2,5", "12.345", "", "-1", "1,00", "1.000,50", "abc", "1e3", ".", "99999999999999999999", "1,0000"])
    func amountsItRefuses(text: String) {
        #expect(FormParsing.cents(text, currency: "USD") == nil)
    }

    @Test func noDecimalsWhereTheCurrencyHasNone() {
        #expect(FormParsing.cents("50.5", currency: "JPY") == nil)
    }

    @Test func basisPoints() {
        #expect(FormParsing.basisPoints("12.5") == 1250)
        #expect(FormParsing.basisPoints("100") == 10_000)
        #expect(FormParsing.basisPoints("0.05%") == 5)
        for text in ["100.01", "2,5", "", "-1", "1.234"] { #expect(FormParsing.basisPoints(text) == nil) }
        #expect(FormParsing.basisPoints("3.5", max: 300) == nil)
    }

    @Test func wholeNumber() {
        #expect(FormParsing.wholeNumber("1,234") == 1234)
        #expect(FormParsing.wholeNumber("0") == 0)
        for text in ["1.5", "", "-2", "1,2"] { #expect(FormParsing.wholeNumber(text) == nil) }
    }

    @Test func editableText() {
        #expect(FormParsing.text(cents: 100_050, currency: "USD") == "1000.50")
        #expect(FormParsing.text(cents: 5000, currency: "JPY") == "5000")
        #expect(FormParsing.text(basisPoints: 1250) == "12.5")
        #expect(FormParsing.text(basisPoints: 2000) == "20")
        #expect(FormParsing.text(basisPoints: 5) == "0.05")
    }
}
