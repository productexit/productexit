package com.productexit.app.feature.account

import androidx.lifecycle.SavedStateHandle
import com.productexit.app.TestApi
import com.productexit.app.core.net.WireJson
import com.productexit.app.model.User
import java.io.File
import java.time.Instant
import java.time.ZoneId
import java.util.Locale
import kotlinx.serialization.json.jsonObject
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The lines of a schema in the API contract. */
internal fun contractSchema(name: String): List<String> {
    val contract = File(repository, "server/api/openapi.yaml").readText()
    val start = contract.indexOf("\n    $name:\n")
    check(start >= 0) { "$name isn't in the contract" }
    return contract.substring(start).split("\n").drop(2).takeWhile { it.startsWith("      ") }
}

class EditProfileTest {
    private val ada = """"firstName":"Ada","lastName":"Byron","about":"Maths","expertise":["SQL"]"""

    private suspend fun draft(t: TestApi, saved: SavedStateHandle = SavedStateHandle()) =
        t.signInWith(me(more = ada)).let { EditProfileViewModel(it, it.user!!, saved) }

    private suspend fun EditProfileViewModel.send() {
        save()
        until { !state.busy }
    }

    @Test
    fun `the body holds only documented fields`() {
        val user = User(id = "u", email = "a@x.test", displayName = "A")
        val update = ProfileUpdate.of(user, " Ada ", "B", "x", listOf("y"), "b@x.test", "pw")
        val body = WireJson.encodeToJsonElement(ProfileUpdate.serializer(), update).jsonObject
        assertEquals(setOf("firstName", "lastName", "email", "currentPassword", "about", "expertise"), body.keys)
        assertEquals("Ada", update.firstName)
        val schema = contractSchema("ProfileUpdate")
        for (key in body.keys) assertTrue(key, schema.any { it.trim().startsWith("$key:") })
    }

    @Test
    fun `the password goes only with a new address`() {
        val user = User(id = "u", email = "a@x.test", displayName = "A")
        assertEquals("pw", ProfileUpdate.of(user, email = "b@x.test", password = "pw").currentPassword)
        assertNull(ProfileUpdate.of(user, email = "A@X.test", password = "pw").currentPassword)
        assertNull(ProfileUpdate.of(user, password = "pw").currentPassword)
    }

    @Test
    fun `saves what changed over what the server has now`() = accountTest { t ->
        val draft = draft(t)
        assertFalse(draft.state.hasChanges)
        draft.setAbout(" Engines ")
        assertTrue(draft.state.hasChanges)
        // Changed on the website since.
        var about = "Maths"
        t.on(ME) {
            if (it.method == "PATCH") about = "Engines"
            me(email = "new@x.test", more = """"firstName":"Augusta","lastName":"Byron","about":"$about","expertise":["SQL","Go"]""")
        }
        draft.send()
        assertEquals(
            listOf(json("""{"firstName":"Augusta","lastName":"Byron","email":"new@x.test","about":"Engines","expertise":["SQL","Go"]}""")),
            t.sent("PATCH", ME),
        )
        assertTrue(draft.state.saved)
        assertEquals("Augusta", draft.state.form.firstName)
        draft.setAbout("More")
        assertFalse(draft.state.saved)
    }

    @Test
    fun `opening it picks up the website's changes and keeps theirs`() = accountTest { t ->
        val draft = draft(t)
        draft.setLastName("Lovelace")
        t.on(ME) { me(more = """"firstName":"Augusta","lastName":"King","about":"Engines","expertise":[]""") }
        draft.load()
        until { draft.state.form.firstName == "Augusta" }
        assertEquals("Lovelace", draft.state.form.lastName)
        assertEquals("Engines", draft.state.form.about)
        draft.setLastName("King")
        assertFalse(draft.state.hasChanges)
    }

    @Test
    fun `what was typed outlives the process`() = accountTest { t ->
        val saved = SavedStateHandle()
        draft(t, saved).setAbout("Half a sentence")
        val again = draft(t, saved)
        assertEquals("Half a sentence", again.state.form.about)
        assertTrue(again.state.hasChanges)
    }

    @Test
    fun `each problem sits on its field`() = accountTest { t ->
        val draft = draft(t)
        draft.setFirstName(" ")
        draft.setLastName("")
        draft.setAbout("a".repeat(2001))
        draft.save()
        assertEquals(ProfileField.FirstName, draft.state.firstProblem)
        assertEquals(3, draft.state.problems.size)
        draft.setFirstName("a".repeat(60))
        draft.setLastName("b".repeat(20))
        draft.setAbout("")
        draft.save()
        assertTrue(draft.state.problems[ProfileField.LastName]!!.contains("80"))
        assertEquals(0, t.sent("PATCH", ME).size)
    }

    @Test
    fun qualifications() = accountTest { t ->
        val draft = draft(t)
        fun add(text: String) {
            draft.setQualification(text)
            draft.addQualification()
        }
        add(" SQL ")
        assertNotNull(draft.state.problems[ProfileField.Expertise])
        for (n in 2..12) add("Skill $n")
        assertEquals(12, draft.state.form.expertise.size)
        assertTrue(draft.state.problems.isEmpty())
        add("One more")
        assertNotNull(draft.state.problems[ProfileField.Expertise])
        draft.removeQualification("SQL")
        draft.send() // what is typed but not added goes too
        assertTrue(t.calls(ME).last { it.method == "PATCH" }.body.contains(""""Skill 12","One more"]"""))
        add("a".repeat(81))
        assertNotNull(draft.state.problems[ProfileField.Expertise])
        add("  ")
        assertEquals("", draft.state.form.qualification)
    }

    @Test
    fun `refusals keep what they typed`() = accountTest { t ->
        val draft = draft(t)
        t.on(ME) { if (it.method == "PATCH") TestApi.error(400, "OBJECTIONABLE_CONTENT", "Remove it.") else me(more = ada) }
        draft.setAbout("Rude")
        draft.send()
        assertEquals(mapOf(ProfileField.About to "Remove it."), draft.state.problems)
        assertTrue(draft.state.hasChanges)
        draft.setFirstName("Rude")
        draft.send() // either one
        assertEquals("Remove it.", draft.state.notice)
    }

    @Test
    fun `a lost answer that saved it counts as saved`() = accountTest { t ->
        val draft = draft(t)
        var about = "Maths"
        t.on(ME) { if (it.method == "PATCH") lost else me(more = ada.replace("Maths", about)) }
        draft.setAbout("Engines")
        draft.send()
        assertNotNull(draft.state.notice)
        about = "Engines"
        draft.send()
        assertTrue(draft.state.saved)
        assertNull(draft.state.notice)
    }

    @Test
    fun `it is never saved to someone else`() = accountTest { t ->
        val draft = draft(t)
        draft.setAbout("Mine")
        t.session.signOut()
        t.signInWith(me("bob"), "bob")
        draft.send()
        assertNotNull(draft.state.notice)
        assertEquals(0, t.sent("PATCH", ME).size)
    }
}

class PhotoCropTest {
    @Test
    fun `the photo always fills the square`() {
        val crop = PhotoCrop(zoom = 0.2, x = 5.0, y = 5.0).clamped(300, 100)
        assertEquals(PhotoCrop(1.0, 1.0, 0.0), crop)
        assertEquals(PhotoCrop.Square(0.0, 0.0, 100.0), crop.square(300, 100))
        assertEquals(PhotoCrop.Square(200.0, 0.0, 100.0), PhotoCrop(x = -9.0).square(300, 100))
        assertEquals(PhotoCrop.Square(0.0, 200.0, 100.0), PhotoCrop(y = -9.0).square(100, 300))
        assertEquals(4.0, PhotoCrop(zoom = 99.0).clamped(300, 100).zoom, 0.0)
        assertEquals(PhotoCrop.Square(125.0, 25.0, 50.0), PhotoCrop(zoom = 2.0).square(300, 100))
    }
}

private const val BUYER = "/api/v1/me/buyer-profile"
private const val PROOF = "/api/v1/me/proof-of-funds"

/** `GET /api/v1/me/buyer-profile`. The last of two fields with one name wins, so [fields] replaces the defaults. */
private fun profile(vararg fields: Pair<String, String>, proof: String = """"status":"none","pending":false"""): MockResponse {
    val all = linkedMapOf(
        "saved" to "true", "buyerType" to "\"family_office\"", "companyName" to "\"Acme\"", "about" to "\"We buy tools.\"",
        "budgetMinCents" to "5000000", "budgetMaxCents" to "null", "currency" to "\"USD\"",
        "categories" to """["developer_tools","space_travel"]""", "businessModels" to """["subscription"]""",
        "minMrrCents" to "null", "maxMrrCents" to "1000050", "acquisitionsCount" to "3",
        "linkedinUrl" to "\"https://www.linkedin.com/in/acme\"", "websiteUrl" to "\"\"", "completeness" to "70",
        "openToInvitations" to "false", "proof" to "{$proof}",
    )
    all.putAll(fields)
    return TestApi.json("""{"profile":{${all.entries.joinToString(",") { "\"${it.key}\":${it.value}" }}}}""")
}

private const val WAITING = """"status":"pending","pending":true"""

class BuyerProfileTest {
    private var now = profile()
    private var onPut: () -> MockResponse = { now }

    private suspend fun draft(t: TestApi, saved: SavedStateHandle = SavedStateHandle()): BuyerProfileViewModel {
        val account = t.signInWith(me())
        t.on(BUYER) { if (it.method == "PUT") onPut() else now }
        val draft = BuyerProfileViewModel(account, saved)
        draft.load()
        until { draft.state.original.companyName.isNotEmpty() && draft.state.completeness > 0 }
        return draft
    }

    private suspend fun BuyerProfileViewModel.send() {
        save()
        until { !state.busy }
    }

    private fun BuyerProfileViewModel.type(field: BuyerField, change: BuyerForm.() -> BuyerForm) = edit(field, change)

    @Test
    fun `the PUT sends every documented field and keeps what it doesn't show`() = accountTest { t ->
        val draft = draft(t)
        draft.type(BuyerField.CompanyName) { copy(companyName = " Acme Labs ") }
        draft.send()
        val sent = t.sent("PUT", BUYER).single().jsonObject
        val documented = contractSchema("BuyerProfileUpdate").dropWhile { "properties:" !in it }.drop(1)
            .filter { it.startsWith("        ") && !it.startsWith("         ") }.map { it.trim().substringBefore(':') }
        assertEquals(documented.toSet(), sent.keys)
        // What this version can't show or doesn't know goes back as it came, and an empty amount as null.
        assertEquals(
            json(
                """{"buyerType":"family_office","companyName":"Acme Labs","about":"We buy tools.","budgetMinCents":5000000,
                "budgetMaxCents":null,"currency":"USD","categories":["developer_tools","space_travel"],"businessModels":["subscription"],
                "minMrrCents":null,"maxMrrCents":1000050,"acquisitionsCount":3,"linkedinUrl":"https://www.linkedin.com/in/acme",
                "websiteUrl":"","openToInvitations":false}""",
            ),
            sent,
        )
    }

    @Test
    fun `saves what changed over what the website changed since`() = accountTest { t ->
        val draft = draft(t)
        draft.type(BuyerField.About) { copy(about = "Developer tools only.") }
        draft.toggleCategory("developer_tools")
        draft.toggleCategory("legal")
        draft.toggleModel("seat_based")
        now = profile(
            "companyName" to "\"Acme Holdings\"", "categories" to """["developer_tools","space_travel","finance"]""", "businessModels" to "[]",
        )
        draft.send()
        val sent = t.sent("PUT", BUYER).single().jsonObject
        assertEquals(json("\"Acme Holdings\""), sent["companyName"])
        assertEquals(json("\"Developer tools only.\""), sent["about"])
        assertEquals(json("""["space_travel","finance","legal"]"""), sent["categories"])
        assertEquals(json("""["seat_based"]"""), sent["businessModels"])
    }

    @Test
    fun `a lost answer allows for the server tidying links`() = accountTest { t ->
        val draft = draft(t)
        draft.type(BuyerField.Linkedin) { copy(linkedin = "linkedin.com/in/acme2/") }
        draft.type(BuyerField.Website) { copy(website = "Example.com") }
        onPut = {
            now = profile("linkedinUrl" to "\"https://linkedin.com/in/acme2\"", "websiteUrl" to "\"https://example.com\"")
            lost
        }
        draft.send()
        assertTrue(draft.state.saved)
        assertEquals("https://example.com", draft.state.form.website)
        assertEquals(1, t.sent("PUT", BUYER).size)
    }

    @Test
    fun `a lost answer that didn't save says so`() = accountTest { t ->
        val draft = draft(t)
        draft.type(BuyerField.CompanyName) { copy(companyName = "Acme Labs") }
        onPut = { lost }
        draft.send()
        assertEquals("Bad gateway", draft.state.notice)
        assertEquals("Acme Labs", draft.state.form.companyName)
        assertTrue(draft.state.hasChanges)
    }

    @Test
    fun `shows what the server saved, and what budget sellers see`() = accountTest { t ->
        val draft = draft(t)
        assertNull(draft.state.budgetSellersSee)
        draft.type(BuyerField.BudgetMax) { copy(budgetMax = "750,000") }
        assertNull(draft.state.budgetSellersSee) // not saved yet
        onPut = { profile("budgetMaxCents" to "75000000", "completeness" to "80") }
        draft.send()
        assertEquals("Budget up to $750,000 is what sellers see.", draft.state.budgetSellersSee)
        assertEquals(80, draft.state.completeness)
        assertTrue(draft.state.saved)
        assertFalse(draft.state.hasChanges)
    }

    @Test
    fun `a refusal the server explains goes on its field`() = accountTest { t ->
        val draft = draft(t)
        draft.type(BuyerField.Linkedin) { copy(linkedin = "https://example.com/me") }
        onPut = { TestApi.error(400, "VALIDATION_FAILED", "Use a LinkedIn link, like this.") }
        draft.send()
        assertEquals(mapOf(BuyerField.Linkedin to "Use a LinkedIn link, like this."), draft.state.problems)
        draft.type(BuyerField.Linkedin) { copy(linkedin = "https://www.linkedin.com/in/me") }
        assertTrue(draft.state.problems.isEmpty())
    }

    @Test
    fun `the server's messages name their fields`() {
        val service = File(repository, "server/internal/service/buyer.go").readText()
        for ((start, _) in BuyerProfileViewModel.serverMessages) {
            assertTrue(start, "apierr.Validation(\"$start" in service || "checkMoneyPair(\"$start\"" in service)
        }
    }

    @Test
    fun `each problem is on its field and nothing is sent`() {
        val problems = BuyerProfileViewModel.check(
            BuyerForm(budgetMin = "about 50k", minMrr = "20,000", maxMrr = "10,000", acquisitions = "1001", companyName = "é".repeat(121)),
        )
        assertEquals("Choose the kind of buyer you are.", problems[BuyerField.BuyerType])
        assertEquals("Enter an amount in US dollars, like 250,000.", problems[BuyerField.BudgetMin])
        assertEquals("The minimum MRR can't be higher than the maximum.", problems[BuyerField.MinMrr])
        assertEquals("Enter a whole number from 0 to 1,000.", problems[BuyerField.Acquisitions])
        assertEquals("Use at most 120 characters.", problems[BuyerField.CompanyName])
        val most = BuyerProfileViewModel.check(BuyerForm(buyerType = "fund", budgetMin = "100,000,001"))
        assertEquals(mapOf(BuyerField.BudgetMin to "The most is $100,000,000."), most)
    }

    @Test
    fun `what was typed outlives the process`() = accountTest { t ->
        val saved = SavedStateHandle()
        draft(t, saved).type(BuyerField.About) { copy(about = "Half") }
        val again = draft(t, saved)
        assertEquals("Half", again.state.form.about)
        assertEquals("Acme", again.state.form.companyName)
    }

    @Test
    fun `the account row says how far it is`() = accountTest { t ->
        val account = t.signInWith(me())
        t.on(BUYER) { now }
        assertEquals("70% complete", account.buyerProfile().label)
        now = profile("saved" to "false", "completeness" to "0")
        assertEquals("Not set up", account.buyerProfile().label)
    }

    @Test
    fun `choices are the contract's and labelled as on the website`() {
        val categories = contractSchema("Category").filter { it.startsWith("        - ") }.map { it.drop(10) }
        assertEquals(categories, BuyerChoices.categories)
        val contract = File(repository, "server/api/openapi.yaml").readText()
        assertTrue(contract.contains("enum: [${BuyerChoices.businessModels.joinToString(", ")}]\n    Stage:"))
        val web = File(repository, "clients/web/src/features/marketplace/labels.ts").readText()
        for (it in categories) assertTrue(it, web.contains("case '$it':\n      return '${BuyerChoices.category(it)}'"))
        for (it in BuyerChoices.businessModels) assertTrue(it, web.contains("case '$it':\n      return '${BuyerChoices.model(it)}'"))
        val types = File(repository, "clients/web/src/features/buyers/labels.ts").readText()
        for (it in BuyerType.entries) assertTrue(it.wire, types.contains("case '${it.wire}':\n      return '${it.label}'"))
    }
}

class DollarAmountTest {
    private fun cents(text: String) = DollarAmount.cents(text)

    @Test
    fun `money parses without floating point`() {
        assertEquals(DollarAmount.Parsed.Empty, DollarAmount.parse("  "))
        assertEquals(125_000_000L, cents("$1,250,000"))
        assertEquals(25_000_000L, cents("250 000"))
        assertEquals(1_000_050L, cents("10000.5"))
        assertEquals(7L, cents("0.07"))
        assertEquals(900_719_925_474_099_300L, cents("9007199254740993"))
        for (bad in listOf("12.345", "1e5", "-5", "50k", "1.2.3", "$", ".5", "99999999999999999999", "٣٠٠", "250,50", "1,2345")) {
            assertEquals(bad, DollarAmount.Parsed.Invalid, DollarAmount.parse(bad))
        }
        assertEquals("", DollarAmount.text(null))
        assertEquals("0", DollarAmount.text(0))
        assertEquals("250,000", DollarAmount.text(25_000_000))
        assertEquals("10,000.50", DollarAmount.text(1_000_050))
        assertEquals("9,007,199,254,740,993.07", DollarAmount.text(900_719_925_474_099_307))
    }
}

class ProofOfFundsTest {
    /** Says a file starting with "PIC" is a picture, and draws it in [sizes] bytes, by quality. */
    private class FakePictures(val png: Int = 10, val sizes: (Int) -> Int = { 10 }, val draws: Boolean = true) : Pictures {
        override fun recognizes(bytes: ByteArray) = bytes.decodeToString().startsWith("PIC") || bytes[0] == 0x89.toByte()
        override fun decode(bytes: ByteArray, maxPixels: Long) = if (!draws) null else object : Picture {
            override fun png() = ByteArray(png)
            override fun jpeg(quality: Int) = ByteArray(sizes(quality))
        }
    }

    private val pdf = "%PDF-1.7\n".toByteArray()
    private val png = byteArrayOf(0x89.toByte()) + "PNG\r\n\u001A\nxx".toByteArray()
    private val limit = StatementFile.MAX_BYTES.toInt()

    private fun problem(bytes: ByteArray, pictures: Pictures = FakePictures()) =
        runCatching { StatementFile.prepare(bytes, "x", pictures) }.exceptionOrNull()?.message

    @Test
    fun `sizes are in words`() {
        assertEquals("1 KB", sizeInWords(900))
        assertEquals("150 KB", sizeInWords(150 * 1024))
        assertEquals("1 MB", sizeInWords(1024 * 1024))
        assertEquals("2.4 MB", sizeInWords(2_500_000))
    }

    @Test
    fun `a statement over ten megabytes is refused with its size`() {
        assertEquals("This file is 10.1 MB. A statement can be up to 10 MB.", problem(pdf.copyOf(limit + 1)))
        assertEquals("10 MB", StatementFile.prepare(pdf.copyOf(limit), "May.pdf", FakePictures()).size)
    }

    @Test
    fun `only PDFs and pictures are taken`() {
        assertEquals(StatementProblem.EMPTY, problem(ByteArray(0)))
        assertEquals(StatementProblem.UNSUPPORTED, problem("Account balance: lots".toByteArray()))
        assertEquals(StatementProblem.UNREADABLE, problem("PIC".toByteArray(), FakePictures(draws = false)))
        val file = StatementFile.prepare(pdf, "Bank \"May\".pdf", FakePictures())
        assertEquals("application/pdf" to "Bank \"May\".pdf", file.contentType to file.name)
        assertEquals("statement.pdf", StatementFile.prepare(pdf, "statement", FakePictures()).name)
    }

    /** Drawing it again is what leaves out where it was taken. */
    @Test
    fun `photos are drawn again, and made smaller until they fit`() {
        val photo = StatementFile.prepare("PIC".toByteArray(), "IMG_2.HEIC", FakePictures())
        assertEquals("image/jpeg" to "IMG_2.jpg", photo.contentType to photo.name)
        assertEquals(10, photo.bytes.size)
        val drawn = StatementFile.prepare(png, "IMG_1.PNG", FakePictures(png = 7))
        assertEquals("image/png" to 7, drawn.contentType to drawn.bytes.size)
        val large = FakePictures(png = limit + 1, sizes = { if (it > 50) limit + 1 else 5 })
        val shrunk = StatementFile.prepare(png, "scan.png", large)
        assertEquals("image/jpeg" to "scan.jpg", shrunk.contentType to shrunk.name)
        assertTrue(problem(png, FakePictures(png = limit + 1, sizes = { limit + 1 }))!!.startsWith("This file is"))
    }

    private var now = profile()

    private suspend fun form(t: TestApi): ProofOfFundsViewModel {
        val account = t.signInWith(me())
        t.on(BUYER) { now }
        val form = ProofOfFundsViewModel(account, FakePictures())
        form.load()
        until { form.state.proof != null }
        form.choose { PickedFile("May.pdf", pdf) }
        until { !form.state.opening }
        return form
    }

    private suspend fun ProofOfFundsViewModel.send() {
        upload()
        until { !state.busy }
    }

    @Test
    fun `uploads the statement and shows where it stands`() = accountTest { t ->
        t.on(PROOF) { profile(proof = WAITING) }
        val form = form(t)
        form.upload()
        form.upload()
        until { !form.state.busy }
        assertEquals(ProofStatus.Pending, form.state.proof?.status)
        assertNull(form.state.file)
        assertTrue(form.state.uploaded)
        val body = t.calls(PROOF).single().body
        assertTrue(body.contains("""name="statement"; filename="May.pdf"""") && body.contains("Content-Type: application/pdf"))
    }

    @Test
    fun `a refused upload keeps the file and says why`() = accountTest { t ->
        t.on(PROOF) { TestApi.error(400, "VALIDATION_FAILED", "Upload a PDF.") }
        val form = form(t)
        form.send()
        assertEquals("Upload a PDF.", form.state.notice)
        assertNotNull(form.state.file)
        assertFalse(form.state.uploaded)
    }

    @Test
    fun `a lost answer is checked before saying it failed`() = accountTest { t ->
        t.on(PROOF) { lost }
        val form = form(t)
        form.send()
        assertEquals("Bad gateway", form.state.notice)
        now = profile(proof = WAITING) // it did arrive
        form.send()
        assertTrue(form.state.uploaded)
    }

    @Test
    fun `a lost answer while one is waiting says another replaces it`() = accountTest { t ->
        t.on(PROOF) { lost }
        now = profile(proof = WAITING)
        val form = form(t)
        form.send()
        assertEquals(
            "Bad gateway We couldn't tell whether your statement arrived. Uploading it again replaces the one waiting for review.",
            form.state.notice,
        )
        assertNotNull(form.state.file)
    }

    @Test
    fun `each status says what the website says`() {
        val expires = Instant.parse("2027-03-01T12:00:00Z")
        fun text(state: ProofState) = state.summary(ZoneId.of("UTC"), Locale.US)
        assertEquals("Verified at $250k–$1m until Mar 1, 2027.", text(ProofState(ProofStatus.Verified, "250k_1m", expiresAt = expires)))
        assertEquals(
            "Verified at your tier. A newer statement is waiting for review.", text(ProofState(ProofStatus.Verified, pending = true)),
        )
        assertEquals(
            "Rejected: Too old. Upload a new statement to try again.", text(ProofState(ProofStatus.Rejected, rejectionReason = "Too old.")),
        )
        assertEquals("Rejected. Upload a new statement to try again.", text(ProofState(ProofStatus.Rejected)))
        assertEquals("Your $1m+ proof of funds has expired. Upload a new statement.", text(ProofState(ProofStatus.Expired, "1m_plus")))
        assertEquals("Your verified proof of funds has expired. Upload a new statement.", text(ProofState(ProofStatus.Expired)))
        assertEquals("Under $50k", ProofState(ProofStatus.Verified, "under_50k").label)
        assertEquals("Verified", ProofState(ProofStatus.Verified, "10m_plus").label)
    }

    @Test
    fun `every status in the contract is known, and another decodes safely`() {
        val known = ProofStatus.entries.filter { it != ProofStatus.Unknown }.map { it.wire }
        assertTrue(contractSchema("ProofStatus").any { it.trim() == "enum: [${known.joinToString(", ")}]" })
        assertEquals(ProofStatus.Unknown, WireJson.decodeFromString<ProofState>("""{"status":"reviewing_by_hand"}""").status)
    }
}
