package pando.screens.sessions

import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import pando.components.Choice
import pando.components.Menu
import pando.components.Question
import pando.data.MachineRepository
import pando.data.Session
import pando.data.SessionState
import pando.data.Settings
import pando.data.Workspace
import pando.data.findMachines

/** What a machine has as the user looks at it: which machine that is, what is folded, what waits, and the session that is open. */
class SessionsViewModel(private val settings: Settings, private val saved: SavedStateHandle) : ViewModel() {
	/** The pando of the machine the user named. */
	var repository by mutableStateOf(MachineRepository(settings.host))
		private set

	/** What can be done with what is listed. */
	var actions by mutableStateOf(Actions(repository, ::open))
		private set

	val host get() = repository.host
	val machine get() = repository.machine
	val lost get() = repository.lost

	/** The id of the session in front of the list. It outlives the app, which Android may end while another is used. */
	private var front by mutableStateOf(saved.get<String>("front"))

	/** The session in front of the list, null for none. */
	val opened get() = machine?.sessions?.find { it.id == front }

	private var toggled by mutableStateOf(settings.toggled)

	/** What the list is searched for, as it is typed. */
	val search = TextFieldState()
	val query by derivedStateOf { search.text.trim().toString() }

	val rows by derivedStateOf { machine?.let { treeOf(it, toggled, query) }.orEmpty() }

	/** The sessions that wait for the user, blocked ones first and the longest before the others (alarms in internal/ui). */
	val waiting by derivedStateOf {
		val order = listOf(SessionState.BLOCKED, SessionState.LIMIT, SessionState.EXITED, SessionState.DONE)
		val calling = machine?.run { sessions.filter { it.state in order && setup.harness(it) } }.orEmpty()

		calling.sortedWith(compareBy({ order.indexOf(it.state) }, { it.updated }))
	}

	init {
		if (host.isEmpty()) {
			nameMachine()
		}
	}

	/** Keeps the machine as it is there until cancelled, and of its sessions the open one alone while there is one. */
	suspend fun follow() = coroutineScope {
		launch {
			snapshotFlow { opened?.id }.collect(repository::watch)
		}

		if (host.isNotEmpty()) {
			repository.follow()
		}
	}

	fun open(id: String) {
		search.clearText() // what was looked for is found
		front(id)
	}

	/** Opens the first session the search found. */
	fun openFound() {
		if (query.isEmpty()) {
			return
		}

		rows.firstNotNullOfOrNull { it.item as? TreeItem.Leaf }?.let { open(it.session.id) }
	}

	fun close() = front(null)

	private fun front(id: String?) {
		front = id
		saved["front"] = id
	}

	/** Folds [project], or opens it. All the search found is open: there it asks what to do with it. */
	fun fold(project: TreeItem.Project) {
		if (query.isNotEmpty()) {
			ask(project)

			return
		}

		val folds = machine?.setup?.folded.orEmpty()

		toggle(project.key)

		if (project.folded && !project.top && (project.path in folds) != (project.path in toggled)) {
			toggle(project.path) // or it would be folded once it goes on top
		}
	}

	/** Shows what the row [key] counts, or puts it away. */
	fun toggle(key: String) {
		toggled = if (key in toggled) toggled - key else toggled + key
		settings.toggled = toggled
	}

	/** Asks what to do with [project], which goes up and down among those on top. */
	fun ask(project: TreeItem.Project) {
		val onTop = rows.mapNotNull { it.item as? TreeItem.Project }.filter { it.top && !it.part }.map { it.path }
		val ordered = machine?.setup?.projects.orEmpty()

		actions.menu = actions.of(project, onTop.filter { it in ordered })
	}

	fun ask(worktree: Workspace) {
		actions.menu = actions.of(worktree)
	}

	fun ask(session: Session) {
		actions.menu = Menu(session.name, actions.of(session))
	}

	/** Asks which machine to connect to: of those that let the phone in, or one the user names. */
	fun pickMachine() {
		if (host.isEmpty()) {
			nameMachine()

			return
		}

		val choices = mutableStateListOf(Choice("Another…", run = ::nameMachine))

		actions.menu = Menu("Machines that let this phone in", choices)

		viewModelScope.launch {
			findMachines(known(), repository).collect { name ->
				val note = if (name == host) "connected" else ""

				choices.add(0, Choice(name, note) { connect(name) }) // what is there stays in place
				settings.machines = known() + name
			}
		}
	}

	/** The machines that let the phone in before: they are found though the one it is connected to is off. */
	private fun known(): Set<String> = settings.machines + host

	private fun nameMachine() {
		actions.question = Question("Machine", "Its name in Tailscale.", field = host, yes = "Connect", onYes = ::connect)
	}

	private fun connect(name: String) {
		if (name == host) {
			return
		}

		settings.host = name
		repository = MachineRepository(name)
		actions = Actions(repository, ::open)
	}
}
