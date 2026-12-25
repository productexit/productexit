package com.productexit.app.feature.blocks

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.productexit.app.core.net.ApiException
import com.productexit.app.core.net.mayHaveWorked
import com.productexit.app.core.session.SessionRepository
import com.productexit.app.core.userId
import com.productexit.app.feature.common.Loadable
import com.productexit.app.feature.common.userMessage
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class BlockedPeopleState(
    val people: Loadable<List<BlockedPerson>> = Loadable.Loading,
    /** Why someone is still blocked. */
    val notice: String? = null,
    /** Who was just unblocked. */
    val result: String? = null,
    /** Who is being unblocked, by id. */
    val working: Set<String> = emptySet(),
    /** Who the open question is about. */
    val asking: BlockedPerson? = null,
)

/** @param owner whose list it is. It is empty for anybody else. */
class BlockedPeopleViewModel(
    private val owner: String,
    private val blocks: BlocksRepository,
    private val session: SessionRepository,
) : ViewModel() {
    private val _state = MutableStateFlow(BlockedPeopleState())
    val state: StateFlow<BlockedPeopleState> = _state.asStateFlow()

    private val isTheirs get() = session.current?.user?.id == owner

    init {
        viewModelScope.launch { session.state.userId().collect { if (it != owner) _state.value = BlockedPeopleState() } }
    }

    fun refresh() {
        viewModelScope.launch { load() }
    }

    suspend fun load() {
        if (!isTheirs) return
        _state.update { now ->
            now.copy(
                notice = null,
                result = null,
                people = when (val people = now.people) {
                    is Loadable.Loaded -> people.copy(refreshing = true)
                    else -> Loadable.Loading
                },
            )
        }
        try {
            val people = blocks.list()
            if (people != null && isTheirs) _state.update { it.copy(people = Loadable.Loaded(people)) }
        } catch (e: ApiException) {
            if (!isTheirs) return
            _state.update { now ->
                now.copy(
                    people = when (val people = now.people) {
                        is Loadable.Loaded -> people.copy(refreshError = e.userMessage())
                        else -> Loadable.Failed(e.userMessage())
                    },
                )
            }
        } finally {
            _state.update { now -> (now.people as? Loadable.Loaded)?.let { now.copy(people = it.copy(refreshing = false)) } ?: now }
        }
    }

    fun ask(person: BlockedPerson?) = _state.update { it.copy(asking = person) }

    fun confirm() {
        val person = _state.value.asking ?: return
        ask(null)
        viewModelScope.launch { unblock(person) }
    }

    /** Their row stays until the server agrees. */
    suspend fun unblock(person: BlockedPerson): Boolean {
        val now = _state.value
        val listed = (now.people as? Loadable.Loaded)?.value.orEmpty()
        if (!isTheirs || person !in listed || person.userId in now.working) return false
        _state.update { it.copy(working = it.working + person.userId, notice = null, result = null) }
        var result: String? = null
        var notice: String? = null
        try {
            blocks.unblock(person.userId)
            result = BlockChange.Unblock.done(person.displayName)
        } catch (e: ApiException) {
            notice = "${BlockChange.Unblock.failed(person.displayName, e.mayHaveWorked)}. ${e.userMessage()}"
        }
        if (!isTheirs) return false
        _state.update { state ->
            val people = state.people as? Loadable.Loaded
            state.copy(
                working = state.working - person.userId,
                notice = notice,
                result = result,
                people = if (result == null || people == null) state.people
                else people.copy(value = people.value.filter { it.userId != person.userId }),
            )
        }
        return result != null
    }
}
