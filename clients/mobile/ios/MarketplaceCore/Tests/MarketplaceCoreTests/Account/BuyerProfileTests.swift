import CoreGraphics
import Foundation
import ImageIO
import ProductExitKit
import Testing
import UniformTypeIdentifiers
@testable import MarketplaceCore

private let profilePath = "/api/v1/me/buyer-profile"
private let proofPath = "/api/v1/me/proof-of-funds"

/// `GET /api/v1/me/buyer-profile`, with `fields` replacing the defaults.
private func profile(_ fields: [String: Any] = [:], proof: [String: Any] = [:]) -> HTTPResponse {
    var json: [String: Any] = [
        "saved": true, "buyerType": "family_office", "companyName": "Acme", "about": "We buy tools.",
        "budgetMinCents": 5_000_000, "budgetMaxCents": NSNull(), "currency": "USD",
        "categories": ["developer_tools", "space_travel"], "businessModels": ["subscription"],
        "minMrrCents": NSNull(), "maxMrrCents": 1_000_050, "acquisitionsCount": 3,
        "linkedinUrl": "https://www.linkedin.com/in/acme", "websiteUrl": "", "updatedAt": "2026-12-01T10:00:00Z",
        "completeness": 70, "offerCount": 0, "openToInvitations": false,
    ]
    var state: [String: Any] = ["status": "none", "tier": "", "rejectionReason": "", "expiresAt": NSNull(), "pending": false]
    state.merge(proof) { $1 }
    json["proof"] = state
    json.merge(fields) { $1 }
    let body = try! JSONSerialization.data(withJSONObject: ["profile": json])
    return HTTPResponse(status: 200, body: body)
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct BuyerProfileTests {
    private let server = FakeServer()
    private let session: SessionModel

    init() async {
        session = await server.signedIn()
        server[profilePath] = profile()
    }

    private func draft() async throws -> BuyerProfileDraft {
        BuyerProfileDraft(session: session, profile: try await BuyerAPI(client: session.client).profile())
    }

    private var puts: [[String: Any]] {
        server.requests(to: profilePath).filter { $0.httpMethod == "PUT" }
            .map { (try? JSONSerialization.jsonObject(with: $0.httpBody ?? Data())) as? [String: Any] ?? [:] }
    }

    // MARK: The body

    @Test func thePutSendsEveryDocumentedFieldAndKeepsWhatItDoesntShow() async throws {
        let draft = try await draft()
        draft.companyName = " Acme Labs "
        #expect(await draft.save())
        let sent = try #require(puts.first)

        let contract = try String(contentsOf: repository.appending(path: "server/api/openapi.yaml"), encoding: .utf8)
        let start = try #require(contract.range(of: "\n    BuyerProfileUpdate:\n"))
        let properties = contract[start.upperBound...].split(separator: "\n").prefix { $0.hasPrefix("      ") }
            .drop { !$0.contains("properties:") }.dropFirst()
            .compactMap { $0.trimmingCharacters(in: .whitespaces).split(separator: ":").first.map(String.init) }
        #expect(Set(sent.keys) == Set(properties))

        #expect(sent["companyName"] as? String == "Acme Labs")
        // What this version can't show or doesn't know goes back as it came.
        #expect(sent["buyerType"] as? String == "family_office")
        #expect(sent["categories"] as? [String] == ["developer_tools", "space_travel"])
        #expect(sent["budgetMinCents"] as? Int64 == 5_000_000 && sent["budgetMaxCents"] is NSNull)
        #expect(sent["minMrrCents"] is NSNull && sent["maxMrrCents"] as? Int64 == 1_000_050)
        #expect(sent["acquisitionsCount"] as? Int == 3 && sent["openToInvitations"] as? Bool == false)
        #expect(sent["currency"] as? String == "USD" && sent["linkedinUrl"] as? String == "https://www.linkedin.com/in/acme")
    }

    @Test func savesWhatChangedOverWhatTheWebsiteChangedSince() async throws {
        let draft = try await draft()
        draft.about = "Developer tools only."
        draft.toggle(category: "developer_tools")
        server[profilePath] = profile(["companyName": "Acme Holdings", "categories": ["developer_tools", "space_travel", "finance"]])
        #expect(await draft.save())
        let sent = try #require(puts.first)
        #expect(sent["companyName"] as? String == "Acme Holdings" && sent["about"] as? String == "Developer tools only.")
        // Their removal applies to the website's list, and what the website added stays.
        #expect(sent["categories"] as? [String] == ["space_travel", "finance"])
    }

    @Test func addsAndRemovesApplyToTheServersCurrentLists() async throws {
        let draft = try await draft()
        draft.toggle(category: "space_travel")
        draft.toggle(category: "legal")
        draft.toggle(model: "seat_based")
        server[profilePath] = profile(["categories": ["finance", "space_travel"], "businessModels": []])
        #expect(await draft.save())
        let sent = try #require(puts.first)
        #expect(sent["categories"] as? [String] == ["finance", "legal"])
        #expect(sent["businessModels"] as? [String] == ["seat_based"])
    }

    @Test func aLostAnswerAllowsForTheServerTidyingLinks() async throws {
        let draft = try await draft()
        draft.linkedin = "linkedin.com/in/acme2/"
        draft.website = "Example.com"
        server.answer("PUT \(profilePath)", with: .error(502, "BAD_GATEWAY", "Bad gateway."))
        server[profilePath] = profile(["linkedinUrl": "https://linkedin.com/in/acme2", "websiteUrl": "https://example.com"])
        #expect(await draft.save())
        #expect(draft.notice == nil && draft.linkedin == "https://linkedin.com/in/acme2" && draft.website == "https://example.com")
    }

    @Test func saysWhatBudgetSellersSee() async throws {
        let draft = try await draft()
        #expect(draft.budgetSellersSee == nil) // no maximum saved
        draft.budgetMax = "750,000"
        #expect(draft.budgetSellersSee == nil) // not saved yet
        server.answer("PUT \(profilePath)", with: profile(["budgetMaxCents": 75_000_000]))
        #expect(await draft.save())
        #expect(draft.budgetSellersSee == "Budget up to $750,000 is what sellers see.")
    }

    @Test func showsWhatTheServerSaved() async throws {
        let draft = try await draft()
        draft.linkedin = "linkedin.com/in/acme2"
        server.answer("PUT \(profilePath)", with: profile(["linkedinUrl": "https://linkedin.com/in/acme2", "completeness": 80]))
        #expect(await draft.save())
        #expect(draft.linkedin == "https://linkedin.com/in/acme2" && draft.completeness == 80)
        #expect(draft.isSaved && !draft.hasChanges)
    }

    @Test func aLostAnswerIsCheckedBeforeSayingItFailed() async throws {
        let draft = try await draft()
        draft.companyName = "Acme Labs"
        server.answer("PUT \(profilePath)", with: .error(502, "BAD_GATEWAY", "Bad gateway."))
        // The server did save it: reading it shows the new name.
        server[profilePath] = profile(["companyName": "Acme Labs"])
        #expect(await draft.save())
        #expect(draft.notice == nil && puts.count == 1 && draft.isSaved)
    }

    @Test func aLostAnswerThatDidntSaveSaysSo() async throws {
        let draft = try await draft()
        draft.companyName = "Acme Labs"
        server.answer("PUT \(profilePath)", with: .error(502, "BAD_GATEWAY", "Bad gateway."))
        #expect(await !draft.save())
        #expect(draft.notice == "Bad gateway." && draft.companyName == "Acme Labs" && draft.hasChanges)
    }

    @Test func aRefusalTheServerExplainsGoesOnItsField() async throws {
        let draft = try await draft()
        draft.linkedin = "https://example.com/me"
        draft.about = "Changed too."
        server.answer(
            "PUT \(profilePath)", with: .error(400, "VALIDATION_FAILED", "Use a LinkedIn link, like https://www.linkedin.com/in/yourname.")
        )
        #expect(await !draft.save())
        #expect(draft.problems[.linkedin] == "Use a LinkedIn link, like https://www.linkedin.com/in/yourname." && draft.notice == nil)
        #expect(draft.firstProblem == .linkedin)
        draft.linkedin = "https://www.linkedin.com/in/me"
        #expect(draft.problems[.linkedin] == nil)
    }

    @Test func theServersMessagesNameTheirFields() throws {
        // Each one the draft puts on a field is still what the server says.
        let service = try String(contentsOf: repository.appending(path: "server/internal/service/buyer.go"), encoding: .utf8)
        for prefix in BuyerProfileDraft.serverMessageFields.map(\.prefix) {
            #expect(service.contains("apierr.Validation(\"\(prefix)") || service.contains("checkMoneyPair(\"\(prefix)\""), "\(prefix)")
        }
    }

    // MARK: Checks before sending

    @Test func eachProblemIsOnItsFieldAndNothingIsSent() async throws {
        let draft = try await draft()
        draft.buyerType = .unset
        draft.budgetMin = "about 50k"
        draft.minMrr = "20,000"
        draft.maxMrr = "10,000"
        draft.acquisitions = "1001"
        draft.companyName = String(repeating: "é", count: 121)
        #expect(await !draft.save())
        #expect(draft.problems[.buyerType] == "Choose the kind of buyer you are.")
        #expect(draft.problems[.budgetMin] == "Enter an amount in US dollars, like 250,000.")
        #expect(draft.problems[.minMrr] == "The minimum MRR can't be higher than the maximum.")
        #expect(draft.problems[.acquisitions] == "Enter a whole number from 0 to 1,000.")
        #expect(draft.problems[.companyName] == "Use at most 120 characters.")
        #expect(draft.firstProblem == .buyerType)
        #expect(puts.isEmpty)
    }

    @Test func budgetsAreCheckedAgainstEachOtherAndTheMost() async throws {
        let draft = try await draft()
        draft.budgetMin = "600,000"
        draft.budgetMax = "500,000"
        #expect(await !draft.save())
        #expect(draft.problems[.budgetMin] == "The minimum budget can't be higher than the maximum.")
        draft.budgetMin = "100,000,001"
        draft.budgetMax = ""
        #expect(await !draft.save())
        #expect(draft.problems[.budgetMin] == "The most is $100,000,000.")
        #expect(puts.isEmpty)
    }

    // MARK: Money

    @Test func moneyParsesWithoutFloatingPoint() {
        #expect(DollarAmount.parse("") == .empty && DollarAmount.parse("  ") == .empty)
        #expect(DollarAmount.parse("$1,250,000") == .cents(125_000_000))
        #expect(DollarAmount.parse("250 000") == .cents(25_000_000))
        #expect(DollarAmount.parse("10000.5") == .cents(1_000_050))
        #expect(DollarAmount.parse("0.07") == .cents(7))
        // A Double would make this ...992.
        #expect(DollarAmount.parse("9007199254740993") == .cents(900_719_925_474_099_300))
        for bad in ["12.345", "1e5", "-5", "50k", "1.2.3", "$", ".5", "99999999999999999999", "٣٠٠", "250,50", "1,2345"] {
            #expect(DollarAmount.parse(bad) == .invalid, "\(bad)")
        }
        #expect(DollarAmount.text(nil) == "" && DollarAmount.text(0) == "0")
        #expect(DollarAmount.text(25_000_000) == "250,000" && DollarAmount.text(1_000_050) == "10,000.50")
        #expect(DollarAmount.text(900_719_925_474_099_307) == "9,007,199,254,740,993.07")
    }

    @Test func amountsShowAndGoBackUnchanged() async throws {
        let draft = try await draft()
        #expect(draft.budgetMin == "50,000" && draft.budgetMax == "" && draft.maxMrr == "10,000.50")
        draft.about = "x"
        #expect(await draft.save())
        #expect(puts.first?["maxMrrCents"] as? Int64 == 1_000_050)
    }

    // MARK: Account

    @Test func theAccountRowSaysHowFarItIs() async throws {
        let api = BuyerAPI(client: session.client)
        #expect(BuyerProfileDraft.label(try await api.profile()) == "70% complete")
        server[profilePath] = profile(["saved": false, "completeness": 0])
        #expect(BuyerProfileDraft.label(try await api.profile()) == "Not set up")
    }

    @Test func choicesAreTheContractsAndLabelledAsOnTheWebsite() throws {
        let contract = try String(contentsOf: repository.appending(path: "server/api/openapi.yaml"), encoding: .utf8)
        let start = try #require(contract.range(of: "\n    Category:\n"))
        let categories = contract[start.upperBound...].split(separator: "\n").prefix { $0.hasPrefix("      ") }
            .filter { $0.hasPrefix("        - ") }.map { String($0.dropFirst(10)) }
        #expect(BuyerChoices.categories == categories)
        #expect(contract.contains("enum: [\(BuyerChoices.businessModels.joined(separator: ", "))]\n    Stage:"))
        let web = try String(contentsOf: repository.appending(path: "clients/web/src/features/marketplace/labels.ts"), encoding: .utf8)
        for category in categories {
            #expect(web.contains("case '\(category)':\n      return '\(BuyerChoices.label(category: category))'"), "\(category)")
        }
        for model in BuyerChoices.businessModels {
            #expect(web.contains("case '\(model)':\n      return '\(BuyerChoices.label(model: model))'"), "\(model)")
        }
        let types = try String(contentsOf: repository.appending(path: "clients/web/src/features/buyers/labels.ts"), encoding: .utf8)
        for type in BuyerType.choices { #expect(types.contains("case '\(type.rawValue)':\n      return '\(type.label)'")) }
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct ProofOfFundsTests {
    private let server = FakeServer()
    private let session: SessionModel

    init() async {
        session = await server.signedIn()
        server[profilePath] = profile()
    }

    private static let pdf = Data("%PDF-1.7\n".utf8)

    private func picture(_ type: UTType, width: Int = 40, height: Int = 30, noise: Bool = false) throws -> Data {
        let context = try #require(CGContext(
            data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: width * 4, space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue
        ))
        context.setFillColor(CGColor(red: 0, green: 0.5, blue: 1, alpha: 1))
        context.fill(CGRect(x: 0, y: 0, width: width, height: height))
        if noise {
            var random = SystemRandomNumberGenerator()
            let bytes = try #require(context.data).assumingMemoryBound(to: UInt8.self)
            for index in 0..<(width * height * 4) { bytes[index] = UInt8.random(in: 0...255, using: &random) }
        }
        let data = NSMutableData()
        let destination = try #require(CGImageDestinationCreateWithData(data, type.identifier as CFString, 1, nil))
        CGImageDestinationAddImage(destination, try #require(context.makeImage()), [
            kCGImagePropertyGPSDictionary: [kCGImagePropertyGPSLatitude: 39.7, kCGImagePropertyGPSLatitudeRef: "N"],
        ] as CFDictionary)
        #expect(CGImageDestinationFinalize(destination))
        return data as Data
    }

    // MARK: Choosing

    @Test func aStatementOverTenMegabytesIsRefusedBeforeUploadWithItsSize() async {
        let form = ProofOfFundsForm(session: session)
        await form.choose(data: Self.pdf + Data(count: 10 * 1024 * 1024 + 1 - Self.pdf.count), name: "May.pdf")
        #expect(form.file == nil)
        #expect(form.notice == "This file is 10.1 MB. A statement can be up to 10 MB.")
        #expect(await !form.upload())
        #expect(server.requests(to: proofPath).isEmpty)

        await form.choose(data: Self.pdf + Data(count: 10 * 1024 * 1024 - Self.pdf.count), name: "May.pdf")
        #expect(form.notice == nil && form.file?.size == "10 MB")
    }

    @Test func aFileOnDiskIsMeasuredBeforeItIsRead() async throws {
        let form = ProofOfFundsForm(session: session)
        let file = FileManager.default.temporaryDirectory.appending(path: "statement-\(UUID().uuidString).pdf")
        FileManager.default.createFile(atPath: file.path, contents: nil)
        defer { try? FileManager.default.removeItem(at: file) }
        let handle = try FileHandle(forWritingTo: file)
        try handle.truncate(atOffset: 25 * 1024 * 1024)
        try handle.close()
        await form.choose(file: file)
        #expect(form.notice == "This file is 25 MB. A statement can be up to 10 MB." && form.file == nil)
    }

    @Test func sizesAreInWords() {
        #expect(StatementFile.size(900) == "1 KB")
        #expect(StatementFile.size(150 * 1024) == "150 KB")
        #expect(StatementFile.size(1024 * 1024) == "1 MB")
        #expect(StatementFile.size(2_500_000) == "2.4 MB")
    }

    @Test func onlyPDFsAndPicturesAreTaken() async throws {
        let form = ProofOfFundsForm(session: session)
        await form.choose(data: Data("Account balance: lots".utf8), name: "statement.txt")
        #expect(form.file == nil && form.notice == "Choose a PDF or a picture of your statement.")
        await form.choose(data: Data(), name: "empty.pdf")
        #expect(form.file == nil && form.notice == "That file is empty. Choose another one.")

        await form.choose(data: Self.pdf, name: "Bank \"May\".pdf")
        #expect(form.file?.contentType == "application/pdf" && form.file?.name == "Bank \"May\".pdf" && form.notice == nil)
        await form.choose(data: try picture(.png), name: "IMG_1.PNG")
        let file = try #require(form.file)
        #expect(file.contentType == "image/png" && file.name == "IMG_1.PNG")
        // Still a PNG, without where it was taken.
        let source = try #require(CGImageSourceCreateWithData(file.data as CFData, nil))
        #expect(CGImageSourceGetType(source) as String? == UTType.png.identifier)
        let properties = try #require(CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any])
        #expect(properties[kCGImagePropertyGPSDictionary] == nil)
    }

    @Test func otherPicturesBecomeJPEGsWithNoTraceOfWhereTheyWereTaken() async throws {
        let form = ProofOfFundsForm(session: session)
        for type in [UTType.tiff, .jpeg] {
            await form.choose(data: try picture(type), name: "IMG_2.HEIC")
            let file = try #require(form.file)
            #expect(file.contentType == "image/jpeg" && file.name == "IMG_2.jpg")
            let source = try #require(CGImageSourceCreateWithData(file.data as CFData, nil))
            #expect(CGImageSourceGetType(source) as String? == UTType.jpeg.identifier)
            let properties = try #require(CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any])
            #expect(properties[kCGImagePropertyGPSDictionary] == nil)
        }
    }

    @Test func aPictureOverTheLimitIsMadeSmaller() async throws {
        let form = ProofOfFundsForm(session: session)
        let big = try picture(.png, width: 2400, height: 2400, noise: true)
        #expect(big.count > StatementFile.maxBytes)
        await form.choose(data: big, name: "scan.png")
        let file = try #require(form.file)
        #expect(file.contentType == "image/jpeg" && file.name == "scan.jpg" && file.data.count <= StatementFile.maxBytes)
    }

    @Test func aPictureThatCantBeDrawnIsUnreadableNotTooLarge() async {
        let form = ProofOfFundsForm(session: session)
        // A JPEG's first bytes, then nothing a picture can be drawn from.
        await form.choose(data: Data([0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10]) + Data("JFIF".utf8) + Data(count: 40), name: "broken.jpg")
        #expect(form.file == nil && form.notice == StatementProblem.unreadable.message)
    }

    // MARK: Uploading

    @Test func uploadsTheStatementAndShowsWhereItStands() async throws {
        let form = ProofOfFundsForm(session: session)
        await form.load()
        #expect(form.proof?.status == .noProof)
        await form.choose(data: Self.pdf, name: "May.pdf")
        server[proofPath] = profile(proof: ["status": "pending", "pending": true])
        #expect(await form.upload())
        #expect(form.proof?.status == .pending && form.file == nil && form.isUploaded)
        let request = try #require(server.requests(to: proofPath).first)
        #expect(request.httpMethod == "POST")
        let body = String(decoding: request.httpBody ?? Data(), as: UTF8.self)
        #expect(body.contains(#"name="statement"; filename="May.pdf""#) && body.contains("Content-Type: application/pdf"))
    }

    @Test func aRefusedUploadKeepsTheFileAndSaysWhy() async throws {
        let form = ProofOfFundsForm(session: session)
        await form.choose(data: Self.pdf, name: "May.pdf")
        server[proofPath] = .error(400, "VALIDATION_FAILED", "Upload a PDF, JPEG, PNG, GIF, or WebP.")
        #expect(await !form.upload())
        #expect(form.notice == "Upload a PDF, JPEG, PNG, GIF, or WebP." && form.file != nil && !form.isUploaded)
    }

    @Test func aLostAnswerIsCheckedBeforeSayingItFailed() async throws {
        let form = ProofOfFundsForm(session: session)
        await form.load()
        await form.choose(data: Self.pdf, name: "May.pdf")
        server[proofPath] = .error(502, "BAD_GATEWAY", "Bad gateway.")
        // It did arrive: a statement is now waiting.
        server[profilePath] = profile(proof: ["status": "pending", "pending": true])
        #expect(await form.upload())
        #expect(form.proof?.pending == true && form.notice == nil && server.requests(to: proofPath).count == 1)
    }

    @Test func aLostAnswerWithNothingWaitingSaysSo() async throws {
        let form = ProofOfFundsForm(session: session)
        await form.load()
        await form.choose(data: Self.pdf, name: "May.pdf")
        server[proofPath] = .error(502, "BAD_GATEWAY", "Bad gateway.")
        #expect(await !form.upload())
        #expect(form.notice == "Bad gateway." && form.file != nil)
    }

    @Test func aLostAnswerWhileOneIsWaitingSaysAnotherReplacesIt() async throws {
        server[profilePath] = profile(proof: ["status": "pending", "pending": true])
        let form = ProofOfFundsForm(session: session)
        await form.load()
        await form.choose(data: Self.pdf, name: "May.pdf")
        server[proofPath] = .error(502, "BAD_GATEWAY", "Bad gateway.")
        #expect(await !form.upload())
        #expect(form.notice == "Bad gateway. We couldn't tell whether your statement arrived. Uploading it again replaces the one waiting for review.")
        #expect(form.file != nil)
    }

    @Test func closingAsksWhileAFileWaitsAndNotWhileItUploads() async throws {
        let form = ProofOfFundsForm(session: session)
        #expect(form.closing == .close)
        await form.choose(data: Self.pdf, name: "May.pdf")
        #expect(form.closing == .ask)
        server.hold(proofPath)
        server[proofPath] = profile(proof: ["status": "pending", "pending": true])
        let uploading = Task { await form.upload() }
        await server.waitForRequest(to: proofPath)
        #expect(form.closing == .wait)
        server.release(proofPath)
        #expect(await uploading.value)
        #expect(form.closing == .close)
    }

    // MARK: Where it stands

    @Test func aStatusThisVersionDoesntKnowDecodesSafely() async throws {
        server[profilePath] = profile(proof: ["status": "reviewing_by_hand", "tier": "10m_plus"])
        let proof = try await BuyerAPI(client: session.client).profile().proof
        #expect(proof.status == .unknown && proof.tier == .unknown)
        #expect(proof.label == "Unknown")
        #expect(proof.summary.text == "This version of the app doesn't know how your proof of funds stands. Update the app, or look on the website.")
    }

    @Test func eachStatusSaysWhatTheWebsiteSays() throws {
        let utc = TimeZone(identifier: "UTC")!
        let expires = try Date("2027-03-01T12:00:00Z", strategy: .iso8601)
        func state(_ status: ProofStatus, tier: ProofTier = .unset, reason: String = "", pending: Bool = false, expires: Date? = nil) -> ProofState {
            ProofState(status: status, tier: tier, rejectionReason: reason, expiresAt: expires, pending: pending)
        }
        let locale = Locale(identifier: "en_US")
        #expect(state(.verified, tier: .from250kTo1m, expires: expires).summary(locale: locale, timeZone: utc).text
            == "Verified at $250k–$1m until Mar 1, 2027.")
        #expect(state(.verified, pending: true).summary(locale: locale, timeZone: utc).text
            == "Verified at your tier. A newer statement is waiting for review.")
        #expect(state(.pending).summary.text == "Your statement is waiting for review.")
        #expect(state(.rejected, reason: "The statement is older than 90 days.").summary.text
            == "Rejected: The statement is older than 90 days. Upload a new statement to try again.")
        #expect(state(.rejected).summary.text == "Rejected. Upload a new statement to try again.")
        #expect(state(.expired, tier: .over1m).summary.text == "Your $1m+ proof of funds has expired. Upload a new statement.")
        #expect(state(.expired).summary.text == "Your verified proof of funds has expired. Upload a new statement.")
        #expect(state(.noProof).summary.text == "You haven't added proof of funds yet.")
        #expect([ProofStatus.noProof, .pending, .verified, .rejected, .expired].map { state($0).label }
            == ["Not added", "Being reviewed", "Verified", "Rejected", "Expired"])
        #expect(state(.verified, tier: .under50k).label == "Under $50k")
    }

    @Test func everyStatusInTheContractIsKnown() throws {
        let contract = try String(contentsOf: repository.appending(path: "server/api/openapi.yaml"), encoding: .utf8)
        let statuses: [ProofStatus] = [.noProof, .pending, .verified, .rejected, .expired]
        #expect(contract.contains("    ProofStatus:\n      type: string\n      enum: [\(statuses.map(\.rawValue).joined(separator: ", "))]\n"))
    }
}
