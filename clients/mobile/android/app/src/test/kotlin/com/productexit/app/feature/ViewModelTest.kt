package com.productexit.app.feature

import com.productexit.app.TestApi
import com.productexit.app.eventually
import com.productexit.app.feature.auth.SignInStep
import com.productexit.app.feature.auth.SignInViewModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class ViewModelTest {
    private val main = StandardTestDispatcher()

    @Before fun setUp() = Dispatchers.setMain(main)
    @After fun tearDown() = Dispatchers.resetMain()

    @Test
    fun `an expired two-factor step goes back to the password`() = TestApi().use { t ->
        Dispatchers.setMain(Dispatchers.Default)
        val vm = SignInViewModel(t.session)
        t.on(TestApi.LOGIN) { TestApi.json("""{"mfaRequired":true,"mfaToken":"m1"}""") }
        t.on(TestApi.MFA) { TestApi.error(401, "MFA_INVALID_CODE", "Wrong code.") }
        runBlocking {
            vm.submitPassword(" ann@example.com ", " secret ")
            eventually { vm.state.value.step == SignInStep.SecondFactor }
            assertEquals("""{"email":"ann@example.com","password":" secret "}""", t.calls(TestApi.LOGIN).single().body)

            vm.submitCode("123 456")
            eventually { vm.state.value.error == "Wrong code." }
            assertEquals(SignInStep.SecondFactor, vm.state.value.step)
            assertEquals("""{"mfaToken":"m1","code":"123456"}""", t.calls(TestApi.MFA).single().body)

            t.on(TestApi.MFA) { TestApi.error(401, "MFA_CHALLENGE_EXPIRED", "Start again.") }
            vm.submitCode("123456")
            eventually { vm.state.value.error == "Start again." }
            assertEquals(SignInStep.Password, vm.state.value.step)
        }
    }
}
