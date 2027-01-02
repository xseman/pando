package pando

import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.MainScope
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import org.json.JSONObject
import java.io.IOException

/** What a machine has: its sessions, the checkouts of its projects in the user's order, and how pando is set up there. */
data class Machine(
	val sessions: List<Session>,
	val workspaces: List<Workspace>,
	val setup: Setup,
)

/** The pando of [host] as the phone last heard of it, and the way to ask it for things. */
class Remote(val host: String) {
	val daemon = Daemon(host)

	/** Of the process: what the user asked for goes out though the screen it was asked on is gone. */
	private val scope = MainScope()
	private val turn = Mutex()

	/** Null until it told. */
	var machine by mutableStateOf<Machine?>(null)
		private set

	/** Why it is out of reach, null when it is not. */
	var lost by mutableStateOf<String?>(null)
		private set

	/** The session in front of the list. Of the others nothing is asked meanwhile: all of them are a hundred times as much. */
	private var watched: String? = null
	private val stale = Channel<Unit>(Channel.CONFLATED) // once for all that changed while it asked
	private val line = Line(daemon)

	/** The session that drew, or none when any may have. */
	val drawn = MutableSharedFlow<String?>(extraBufferCapacity = 64, onBufferOverflow = BufferOverflow.DROP_OLDEST)

	/** Why it did not do what it was asked. */
	val messages = SnackbarHostState()

	/** Keeps the [machine] as it is there, connecting again whenever that breaks. */
	suspend fun follow() {
		while (true) {
			try {
				listen()
			} catch (e: IOException) {
				lost = e.reason()
				delay(2_000)
			} finally {
				line.close()
			}
		}
	}

	/** Keeps session [id] up to date, all of them for null. */
	fun watch(id: String?) {
		if (id != watched) {
			watched = id
			stale.trySend(Unit)
		}
	}

	private suspend fun listen() = coroutineScope {
		val changed = mutableSetOf<String>()

		launch {
			for (change in stale) {
				val known = machine
				val moved = changed.remove("workspaces")
				val set = changed.remove("state")

				val setup = async { if (known == null || set) line.setup() else known.setup }
				val workspaces = if (known == null || moved) line.workspaces() else known.workspaces

				machine = Machine(news(workspaces), workspaces, setup.await())
				lost = null
			}
		}

		launch {
			while (true) {
				delay(30_000)
				changed += "workspaces" // no event tells of those git made, nor that the machine fell asleep
				stale.send(Unit)
			}
		}

		daemon.events().collect { event ->
			when (event.kind) {
				"screen" -> drawn.emit(event.id)
				"sessions" -> stale.send(Unit)

				"connected", "workspaces" -> {
					changed += listOf("workspaces", "state") // the order of the projects is in both
					stale.send(Unit)
				}

				"state", "hosts" -> {
					changed += "state"
					stale.send(Unit)
				}
			}

			if (event.kind == "connected") {
				drawn.emit(null)
			}
		}
	}

	/** The sessions as they are, but the others as they were while one is watched. */
	private suspend fun news(workspaces: List<Workspace>): List<Session> {
		val known = machine?.sessions.orEmpty()
		val before = known.find { it.id == watched } ?: return line.sessions(workspaces)

		try {
			val answer = line.call("session.get", json("id" to before.id))
			val now = reading { sessionOf(answer.getJSONObject("result"), workspaces) }

			return known.map { if (it === before) now.copy(fg = before.fg, bg = before.bg) else it }
		} catch (_: Refused) { // it is gone
			return line.sessions(workspaces)
		}
	}

	/** Runs [block], one after another as the user asked for them, and says why it failed. */
	fun ask(block: suspend (Daemon) -> Unit) = tell { turn.withLock { block(daemon) } }

	/** Says [what] takes long, and runs [block] while the others go on. */
	fun ask(what: String, block: suspend (Daemon) -> Unit) {
		say(what)
		tell { block(daemon) }
	}

	private fun tell(block: suspend () -> Unit) {
		scope.launch {
			try {
				block()
			} catch (e: IOException) {
				say(e.reason())
			}
		}
	}

	private fun say(message: String) {
		scope.launch {
			messages.currentSnackbarData?.dismiss()
			messages.showSnackbar(message)
		}
	}
}

private suspend fun Line.workspaces(): List<Workspace> {
	val answer = call("workspace.list")

	return reading { answer.optJSONArray("result").objects().map { Workspace(it) } }
}

private suspend fun Line.setup(): Setup = coroutineScope {
	val (state, hosts, about) = listOf("state.get", "host.list", "ping").map { async { call(it) } }.awaitAll()

	reading {
		Setup(
			state = state.getJSONObject("result"),
			hosts = hosts.optJSONArray("result").objects().map { Host(it) },
			home = about.getJSONObject("result").getString("home"),
		)
	}
}

/** The sessions of Sessions in the TUI: the shells of its Terminal panel belong to a screen the phone has not. */
private suspend fun Line.sessions(workspaces: List<Workspace>): List<Session> {
	val answer = call("session.list")

	val sessions = reading {
		answer.optJSONArray("result").objects().filter { it.getString("agent") != "terminal" }.map { sessionOf(it, workspaces) }
	}

	val colored = sessions.find { it.bg.isNotEmpty() } ?: return sessions

	// One made by a script has no terminal's colors, and its agent is set up for those of the others.
	return sessions.map { if (it.bg.isEmpty()) it.copy(fg = colored.fg, bg = colored.bg) else it }
}

private fun sessionOf(json: JSONObject, workspaces: List<Workspace>): Session {
	val path = json.getString("workspace")

	return Session(json, workspaces.find { it.path == path } ?: Workspace(path, project = ""))
}
