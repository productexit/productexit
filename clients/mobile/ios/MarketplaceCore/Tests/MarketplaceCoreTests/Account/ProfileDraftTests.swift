import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let mePath = "/api/v1/me"
private let ada = #","firstName":"Ada","lastName":"Byron","about":"Maths","expertise":["SQL"]"#

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct ProfileDraftTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let draft: ProfileDraft

    init() async throws {
        session = await server.signedIn(profile: ada)
        draft = ProfileDraft(session: session, user: try #require(session.user))
    }

    private var sent: [[String: Any]] { server.bodies(to: mePath).filter { !$0.isEmpty } }

    // MARK: The body

    @Test func theBodyHoldsOnlyDocumentedFields() throws {
        let contract = try String(contentsOf: repository.appending(path: "server/api/openapi.yaml"), encoding: .utf8)
        let user = User(id: "u", email: "a@x.test", displayName: "A")
        let update = ProfileUpdate(user, firstName: " Ada ", lastName: "B", about: "x", expertise: ["y"], email: "b@x.test", password: "pw")
        let json = try #require(try JSONSerialization.jsonObject(with: APIJSON.encoder().encode(update)) as? [String: Any])
        #expect(Set(json.keys) == ["firstName", "lastName", "email", "currentPassword", "about", "expertise"])
        #expect(json["firstName"] as? String == "Ada")
        let start = try #require(contract.range(of: "\n    ProfileUpdate:\n"))
        let schema = contract[start.upperBound...].split(separator: "\n").prefix { $0.hasPrefix("      ") }
        for key in json.keys {
            #expect(schema.contains { $0.trimmingCharacters(in: .whitespaces).hasPrefix("\(key):") }, "\(key) isn't in the contract")
        }
    }

    @Test func thePasswordGoesOnlyWithANewAddress() {
        let user = User(id: "u", email: "a@x.test", displayName: "A")
        #expect(ProfileUpdate(user, email: "b@x.test", password: "pw").currentPassword == "pw")
        #expect(ProfileUpdate(user, email: "A@X.test", password: "pw").currentPassword == nil)
        #expect(ProfileUpdate(user, password: "pw").currentPassword == nil)
    }

    // MARK: The draft

    @Test func savesWhatChangedOverWhatTheServerHasNow() async {
        #expect(!draft.hasChanges)
        draft.about = " Engines "
        #expect(draft.hasChanges)
        // Changed on the website since.
        server[mePath] = .me(email: "new@x.test", profile: #","firstName":"Augusta","lastName":"Byron","about":"Maths","expertise":["SQL","Go"]"#)
        server.afterPatch = .me(email: "new@x.test", profile: #","firstName":"Augusta","lastName":"Byron","about":"Engines","expertise":["SQL","Go"]"#)
        #expect(await draft.save())
        #expect(sent as NSArray == [[
            "firstName": "Augusta", "lastName": "Byron", "email": "new@x.test", "about": "Engines", "expertise": ["SQL", "Go"],
        ]])
        #expect(draft.isSaved && !draft.hasChanges && draft.firstName == "Augusta" && draft.expertise == ["SQL", "Go"])
        draft.about = "More"
        #expect(!draft.isSaved && draft.hasChanges)
    }

    @Test func aNewNameLeavesTheWebsitesTextAlone() async {
        draft.firstName = "Augusta"
        server[mePath] = .me(profile: #","firstName":"Ada","lastName":"King","about":"Engines","expertise":[]"#)
        #expect(await draft.save())
        #expect(sent.first?["about"] as? String == "Engines" && sent.first?["lastName"] as? String == "King")
        #expect(sent.first?["firstName"] as? String == "Augusta" && sent.first?["currentPassword"] == nil)
    }

    @Test func openingItPicksUpTheWebsitesChangesAndKeepsTheirs() async {
        draft.lastName = "Lovelace"
        server[mePath] = .me(profile: #","firstName":"Augusta","lastName":"King","about":"Engines","expertise":[]"#)
        await draft.load()
        #expect(draft.firstName == "Augusta" && draft.lastName == "Lovelace" && draft.about == "Engines" && draft.expertise.isEmpty)
        draft.lastName = "King"
        #expect(!draft.hasChanges)
    }

    @Test func eachProblemSitsOnItsField() async {
        draft.firstName = " "
        draft.lastName = ""
        draft.about = String(repeating: "a", count: 2001)
        #expect(await !draft.save())
        #expect(draft.firstProblem == .firstName && draft.problems.count == 3 && sent.isEmpty)
        #expect(draft.announcement?.hasPrefix("3 things to fix") == true)
        draft.firstName = "Ada"
        #expect(draft.firstProblem == .lastName)
        draft.firstName = String(repeating: "a", count: 60)
        draft.lastName = String(repeating: "b", count: 20)
        draft.about = ""
        #expect(await !draft.save())
        #expect(draft.problems[.lastName]?.contains("80") == true && sent.isEmpty)
    }

    @Test func qualifications() async {
        draft.qualification = " SQL "
        draft.addQualification()
        #expect(draft.problems[.expertise] != nil && draft.expertise == ["SQL"])
        for n in 2...12 {
            draft.qualification = "Skill \(n)"
            draft.addQualification()
        }
        #expect(draft.expertise.count == 12 && draft.qualification.isEmpty && draft.problems.isEmpty)
        draft.qualification = "One more"
        draft.addQualification()
        #expect(draft.problems[.expertise] != nil && draft.expertise.count == 12)
        draft.removeQualification("SQL")
        #expect(draft.problems.isEmpty)
        #expect(await draft.save()) // what is typed but not added goes too
        #expect((sent.first?["expertise"] as? [String])?.last == "One more" && draft.qualification.isEmpty)
    }

    @Test func aTooLongOrEmptyQualificationIsNotAdded() {
        draft.qualification = String(repeating: "a", count: 81)
        draft.addQualification()
        #expect(draft.problems[.expertise] != nil)
        draft.qualification = "  "
        #expect(!draft.hasChanges)
        draft.addQualification()
        #expect(draft.expertise == ["SQL"])
    }

    @Test func refusalsKeepWhatTheyTyped() async {
        draft.about = "Rude"
        server.patchReply = .error(400, "OBJECTIONABLE_CONTENT", "Remove the offensive language and try again.")
        #expect(await !draft.save())
        #expect(draft.problems[.about] == "Remove the offensive language and try again." && draft.about == "Rude" && draft.hasChanges)
        draft.firstName = "Rude"
        #expect(await !draft.save()) // either one
        #expect(draft.problems.isEmpty && draft.notice != nil && draft.announcement == draft.notice)
    }

    @Test func aLostAnswerThatSavedItCountsAsSaved() async {
        draft.about = "Engines"
        server.patchReply = .error(502, "BAD", "Bad gateway")
        #expect(await !draft.save())
        #expect(draft.notice != nil)
        server.afterPatch = .me(profile: #","firstName":"Ada","lastName":"Byron","about":"Engines","expertise":["SQL"]"#)
        #expect(await draft.save())
        #expect(draft.isSaved && draft.notice == nil)
    }

    @Test func itIsNeverSavedToSomeoneElse() async {
        draft.about = "Mine"
        await session.signOut()
        await server.signIn("u2", to: session)
        #expect(await !draft.save())
        #expect(draft.notice != nil && sent.isEmpty)
    }
}
