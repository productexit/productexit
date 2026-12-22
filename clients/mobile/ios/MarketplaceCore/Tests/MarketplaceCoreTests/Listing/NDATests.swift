import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

// Formwell (listing 20000002…) with the built-in NDA turned on, as Marcus saw it on a real API with demo data:
// nda-agreement.json, esign-consent.json, and signed-documents.json after he signed and Priya approved.

private let formwell = "20000002-0000-4000-8000-000000000002"
private let ndaPath = "/api/v1/listings/\(formwell)/nda"
private let signPath = "/api/v1/listings/\(formwell)/nda/sign"
private let consentPath = "/api/v1/esign-consent"
private let shownHash = "bb6d71fdd9b7fe6b80300133bd6a54600624e766ded3e2053ad258251a557136"

private let documentPath = "/api/v1/listings/\(formwell)/nda/document"
private let pdfBytes = Data("%PDF-1.7 seller NDA".utf8)
private let pdfHash = "e543c40d7c3c20cc487df36d1d51ffddf99b301e7677f677081da5c292b7cac6"

private func customAgreement(hash: String) -> HTTPResponse {
    .json(#"{"agreement":{"kind":"custom","text":"Priya N. uses their own NDA.","documentName":"nda.pdf","sellerName":"Priya N.","documentHash":"\#(hash)"}}"#)
}

private extension FakeServer {
    static func withCustom(hash: String) throws -> FakeServer {
        let server = try withNDA()
        server[ndaPath] = customAgreement(hash: hash)
        server[documentPath] = HTTPResponse(status: 200, body: pdfBytes)
        return server
    }

    static func withNDA() throws -> FakeServer {
        let server = FakeServer()
        server[ndaPath] = HTTPResponse(status: 200, body: try fixture("nda-agreement"))
        server[consentPath] = HTTPResponse(status: 200, body: try fixture("esign-consent"))
        server.answer("POST \(signPath)", with: HTTPResponse(status: 201, body: try fixture("nda-anon")))
        return server
    }
}

@MainActor
private func readyFlow(_ server: FakeServer) async -> NDAFlow {
    let flow = NDAFlow(listingID: formwell, client: server.session().client)
    await flow.load()
    flow.agreesToTerms = true
    flow.signature.agreesToConsent = true
    return flow
}

private var buyer: [String: Any] { ["isSeller": false, "watching": false, "productId": NSNull(), "pendingOffer": NSNull(), "dealId": NSNull()] }

private func notice(status: String, unlocked: Bool = false, listing: String = "published", viewer: [String: Any]? = buyer) throws
    -> ListingSections.NDANotice {
    let page = ListingSections(try detail("nda-anon") {
        $0["nda"] = ["kind": "builtin", "hidden": ["identity", "financials"], "unlocked": unlocked, "status": status]
        $0["status"] = listing
        $0["viewer"] = viewer ?? NSNull()
    })
    return try #require(page.actions?.nda)
}

@MainActor
@Suite struct NDATests {
    @Test func signingSendsTheNameTheConsentAndTheVersionShown() async throws {
        let server = try FakeServer.withNDA()
        let flow = await readyFlow(server)
        #expect(flow.agreement?.kind == .builtin)
        #expect(flow.agreement?.text.hasPrefix("NON-DISCLOSURE AGREEMENT") == true)
        #expect(flow.signature.consent.value?.text.hasPrefix("Consent to electronic records and signatures") == true)

        #expect(await flow.sign(name: "  Marcus \n  Quill "))
        #expect(flow.isSigned)
        let body = try #require(server.bodies(to: signPath).first)
        #expect(body["signedName"] as? String == "Marcus Quill")
        #expect(body["electronicRecordsConsent"] as? Bool == true)
        #expect(body["consentVersion"] as? String == "2026-12-03.1")
        #expect(body["documentHash"] as? String == shownHash)
        #expect(Set(body.keys) == ["signedName", "electronicRecordsConsent", "consentVersion", "documentHash"])
    }

    @Test func aNameMustBeTwoTo120Characters() async throws {
        let server = try FakeServer.withNDA()
        let flow = await readyFlow(server)
        #expect(!(await flow.sign(name: " M ")))
        #expect(flow.signature.nameProblem == "Type your full legal name to sign.")
        #expect(!(await flow.sign(name: String(repeating: "é", count: 121))))
        #expect(flow.signature.nameProblem == "Use at most 120 characters.")
        flow.signature.name = "changed"
        #expect(flow.signature.nameProblem == nil)
        #expect(server.requests(to: signPath).isEmpty)
        #expect(await flow.sign(name: String(repeating: "é", count: 120)))
    }

    @Test func nothingIsSentUntilTheyAgreeToBoth() async throws {
        let server = try FakeServer.withNDA()
        let flow = NDAFlow(listingID: formwell, client: server.session().client)
        await flow.load()
        #expect(!flow.hasEntries)
        flow.agreesToTerms = true
        #expect(flow.hasEntries)
        #expect(!(await flow.sign(name: "Marcus Quill")))
        #expect(flow.notice == "Agree to sign electronically before you sign.")
        flow.agreesToTerms = false
        flow.signature.agreesToConsent = true
        #expect(!(await flow.sign(name: "Marcus Quill")))
        #expect(flow.notice == "Tick that you've read the NDA and agree to its terms.")
        #expect(server.requests(to: signPath).isEmpty)
    }

    /// The seller changed the NDA after it was opened: the new text comes, and they agree to it again.
    @Test func aChangedDocumentIsReadAgainAndAgreedAgain() async throws {
        let server = try FakeServer.withNDA()
        let flow = await readyFlow(server)
        server.answer("POST \(signPath)", with: .error(409, "DOCUMENT_CHANGED", "This document changed since you opened it. Review it again before you sign."))
        let changed = String(decoding: try fixture("nda-agreement"), as: UTF8.self)
            .replacing(shownHash, with: "new-hash").replacing("NON-DISCLOSURE AGREEMENT", with: "MUTUAL NON-DISCLOSURE AGREEMENT")
        server[ndaPath] = .json(changed)

        #expect(!(await flow.sign(name: "Marcus Quill")))
        #expect(flow.documentChanged)
        #expect(server.requests(to: ndaPath).count == 2)
        #expect(flow.agreement?.documentHash == "new-hash")
        #expect(flow.agreement?.text.hasPrefix("MUTUAL") == true)
        #expect(!flow.agreesToTerms && !flow.signature.agreesToConsent)
        #expect(flow.signature.name == "Marcus Quill") // what they typed stays

        flow.agreesToTerms = true
        #expect(!flow.documentChanged)
        flow.signature.agreesToConsent = true
        server.answer("POST \(signPath)", with: HTTPResponse(status: 201, body: try fixture("nda-anon")))
        #expect(await flow.sign(name: "Marcus Quill"))
        #expect(server.bodies(to: signPath).last?["documentHash"] as? String == "new-hash")
    }

    @Test func anOutdatedConsentIsReadAgain() async throws {
        let server = try FakeServer.withNDA()
        let flow = await readyFlow(server)
        let message = "The electronic signature consent has changed. Reload the page, read it, and sign again."
        server.answer("POST \(signPath)", with: .error(409, "ESIGN_CONSENT_OUTDATED", message))
        server[consentPath] = .json(#"{"version":"2027-01-01.1","text":"New wording."}"#)

        #expect(!(await flow.sign(name: "Marcus Quill")))
        #expect(flow.notice == SignatureForm.consentChangedText) // not "Reload the page": the new one is on screen
        #expect(flow.signature.consent.value?.version == "2027-01-01.1")
        #expect(!flow.signature.agreesToConsent)
        #expect(flow.agreesToTerms) // the NDA itself didn't change

        flow.signature.agreesToConsent = true
        server.answer("POST \(signPath)", with: HTTPResponse(status: 201, body: try fixture("nda-anon")))
        #expect(await flow.sign(name: "Marcus Quill"))
        #expect(server.bodies(to: signPath).last?["consentVersion"] as? String == "2027-01-01.1")
    }

    /// What the seller asks of buyers: the server's message, and what would fix it.
    @Test func refusalsShowTheServersMessage() async throws {
        let server = try FakeServer.withNDA()
        let flow = await readyFlow(server)
        server.answer("POST \(signPath)", with: .json(
            #"{"error":{"code":"BUYER_REQUIREMENTS_NOT_MET","message":"This seller requires a verified identity.","missing":["identity"]}}"#,
            status: 403
        ))
        #expect(!(await flow.sign(name: "Marcus Quill")))
        #expect(flow.requirements?.message == "This seller requires a verified identity.")
        #expect(flow.requirements?.actions == [.verifyIdentity])
        #expect(flow.notice == nil)
        server.answer("POST \(signPath)", with: .error(403, "USER_BLOCKED", "You can't contact this person."))
        #expect(!(await flow.sign(name: "Marcus Quill")))
        #expect(flow.requirements == nil)
        #expect(flow.notice == "You can't contact this person.")
        server.answer("POST \(signPath)", with: .error(400, "VALIDATION_FAILED", "Type your full legal name to sign."))
        #expect(!(await flow.sign(name: "Marcus Quill")))
        #expect(flow.signature.nameProblem == "Type your full legal name to sign.")
        #expect(!flow.isSigned)
    }

    @Test func aSecondTapWhileSigningSendsNothing() async throws {
        let server = try FakeServer.withNDA()
        let flow = await readyFlow(server)
        server.hold(signPath)
        async let first = flow.sign(name: "Marcus Quill")
        await server.waitForRequest(to: signPath)
        #expect(flow.isWorking)
        #expect(!(await flow.sign(name: "Marcus Quill")))
        server.release(signPath)
        #expect(await first)
        #expect(server.requests(to: signPath).count == 1)
        #expect(await flow.sign(name: "Marcus Quill")) // already signed: nothing more
        #expect(server.requests(to: signPath).count == 1)
    }

    @Test func anNDAThatDoesNotLoadSaysWhy() async throws {
        let server = try FakeServer.withNDA()
        server[ndaPath] = .error(404, "NOT_FOUND", "This listing doesn't require an NDA.")
        let flow = NDAFlow(listingID: formwell, client: server.session().client)
        await flow.load()
        #expect(flow.state == .failed(message: "This listing doesn't require an NDA."))
        #expect(!(await flow.sign(name: "Marcus Quill")))
    }

    // MARK: A custom NDA

    /// The seller's own PDF: signed only once it has loaded and is the version the server named.
    @Test func aCustomNDAIsSignedOnlyAsShown() async throws {
        let server = try FakeServer.withCustom(hash: pdfHash)
        let flow = NDAFlow(listingID: formwell, client: server.session().client)
        await flow.load()
        #expect(flow.document == .loaded(pdfBytes))
        flow.agreesToTerms = true
        flow.signature.agreesToConsent = true
        #expect(await flow.sign(name: "Marcus Quill"))
        #expect(server.bodies(to: signPath).last?["documentHash"] as? String == pdfHash)
    }

    @Test func aCustomNDAThatHasNotLoadedCannotBeAgreedTo() async throws {
        let server = try FakeServer.withCustom(hash: pdfHash)
        server[documentPath] = .error(500, "INTERNAL", "Something went wrong on our side.")
        let flow = NDAFlow(listingID: formwell, client: server.session().client)
        await flow.load()
        #expect(flow.document == .failed(message: "Something went wrong on our side."))
        flow.agreesToTerms = true
        #expect(!flow.agreesToTerms)
        flow.signature.agreesToConsent = true
        #expect(!(await flow.sign(name: "Marcus Quill")))
        #expect(server.requests(to: signPath).isEmpty)

        server[documentPath] = HTTPResponse(status: 200, body: pdfBytes)
        await flow.loadDocument()
        flow.agreesToTerms = true
        #expect(flow.agreesToTerms)
    }

    /// The PDF that arrived isn't the one the agreement named: the seller replaced it in between.
    @Test func aCustomNDAThatDoesNotMatchIsReadAgain() async throws {
        let server = try FakeServer.withCustom(hash: "0ld")
        server.after(documentPath, ndaPath, answers: customAgreement(hash: pdfHash))
        let flow = NDAFlow(listingID: formwell, client: server.session().client)
        await flow.load()
        #expect(server.requests(to: ndaPath).count == 2)
        #expect(flow.agreement?.documentHash == pdfHash)
        #expect(flow.document == .loaded(pdfBytes))
        #expect(flow.documentChanged)

        // Still not the one named, even after reading again: nothing can be agreed to.
        let stale = try FakeServer.withCustom(hash: "0ld")
        let stuck = NDAFlow(listingID: formwell, client: stale.session().client)
        await stuck.load()
        guard case .failed = stuck.document else { Issue.record("expected a failure"); return }
        stuck.agreesToTerms = true
        #expect(!stuck.agreesToTerms)
    }

    // MARK: Each state of the card

    @Test func unsignedOffersToSign() throws {
        let nda = try notice(status: "none")
        #expect(nda.action == .sign)
        #expect(nda.action.title == "Review and sign the NDA")
        #expect(nda.message == "The seller shares these after you sign an NDA and they approve your request:")
        #expect(!nda.showsSignedCopies)
        #expect(nda.listingID == formwell)
    }

    @Test func signedOutOffersToSignIn() throws {
        let nda = try notice(status: "none", viewer: nil)
        #expect(nda.action == .signIn)
        #expect(nda.action.title == "Sign in to sign the NDA")
        #expect(!nda.showsSignedCopies)
    }

    @Test func pendingSaysWhoIsReviewingAndOffersTheCopy() throws {
        let nda = try notice(status: "pending")
        #expect(nda.action == .none)
        #expect(nda.message.hasSuffix("You signed the NDA and we emailed you a copy. Priya N. is reviewing your request."))
        #expect(nda.showsSignedCopies)
    }

    @Test func approvedShowsEverythingAndOffersTheCopy() throws {
        let nda = try notice(status: "approved", unlocked: true)
        #expect(nda.action == .none)
        #expect(nda.message == "You're seeing confidential details covered by the NDA you signed. Keep them to yourself.")
        #expect(nda.showsSignedCopies)
    }

    @Test func declinedSaysSoAndOffersTheCopy() throws {
        let nda = try notice(status: "declined")
        #expect(nda.action == .none)
        #expect(nda.message.hasSuffix("The seller decided not to share these details with you."))
        #expect(nda.showsSignedCopies)
    }

    /// The server refuses a signature once the listing ended: the button goes on the next load.
    @Test func anEndedListingOffersNoSignature() throws {
        #expect(try notice(status: "none", listing: "ended").action == .none)
        #expect(try notice(status: "none", listing: "ended", viewer: nil).action == .none)
        #expect(try notice(status: "none", listing: "under_offer").action == .sign)
        #expect(try notice(status: "none", listing: "something_new").action == .none)
    }

    @Test func theSellerAndDealPartiesAreNotAsked() throws {
        let seller: [String: Any] = ["isSeller": true, "watching": false, "productId": "p1", "pendingOffer": NSNull(), "dealId": NSNull()]
        let mine = try notice(status: "none", unlocked: true, viewer: seller)
        #expect(mine.action == .reviewSigned && !mine.showsSignedCopies)
        #expect(mine.action.title == "Review signed NDAs")
        // In a deal on it, so unlocked without having signed.
        let party = try notice(status: "none", unlocked: true)
        #expect(party.action == .none && !party.showsSignedCopies)
    }

    // MARK: Signed copies

    @Test func theCopyIsTheirsForThisListing() async throws {
        let server = FakeServer()
        server["/api/v1/me/signed-documents"] = HTTPResponse(status: 200, body: try fixture("signed-documents"))
        let copyPath = "/api/v1/signed-documents/da9d2a5e-dca8-4958-841f-d54ea4291a3a/file"
        server[copyPath] = HTTPResponse(status: 200, body: Data("%PDF-1.7 copy".utf8))
        let copies = SignedNDACopies(listingID: formwell.uppercased(), client: server.session().client)
        await copies.load()
        let documents = try #require(copies.state.value)
        #expect(documents.map(\.id) == ["da9d2a5e-dca8-4958-841f-d54ea4291a3a"]) // not the deal's agreements
        #expect(!copies.isPreparing)
        let utc = TimeZone(identifier: "UTC")!
        let document = documents[0]
        #expect(SignedNDACopies.detail(document, locale: Locale(identifier: "en_US"), timeZone: utc).hasPrefix("Signed Dec 21, 2026 · "))

        let url = try await copies.file(document)
        #expect(try Data(contentsOf: url) == Data("%PDF-1.7 copy".utf8))
        #expect(url.lastPathComponent == document.filename)
        ProtectedFile.remove(url)
        #expect(!FileManager.default.fileExists(atPath: url.deletingLastPathComponent().path))
    }

    @Test func aCopyOnItsWayIsPreparing() async throws {
        let server = FakeServer()
        let preparing = String(decoding: try fixture("signed-documents"), as: UTF8.self).replacing(#""status":"ready""#, with: #""status":"preparing""#)
        server["/api/v1/me/signed-documents"] = .json(preparing)
        let copies = SignedNDACopies(listingID: formwell, client: server.session().client)
        await copies.load()
        #expect(copies.isPreparing)
        let document = try #require(copies.state.value?.first)
        #expect(SignedNDACopies.detail(document).hasSuffix("Preparing the PDF…"))
    }

    @Test func theConsentIsAgreedOnlyForTheWordingShown() async throws {
        let server = try FakeServer.withNDA()
        let form = SignatureForm(client: server.session().client)
        form.agreesToConsent = true
        #expect(!form.agreesToConsent) // nothing shown yet
        await form.loadIfNeeded()
        form.agreesToConsent = true
        await form.loadConsent() // the same version again
        #expect(form.agreesToConsent)
        server[consentPath] = .json(#"{"version":"2027-01-01.1","text":"New wording."}"#)
        await form.loadConsent()
        #expect(!form.agreesToConsent)
        #expect(form.consent.value?.text == "New wording.")
    }
}
