package pando.data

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
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException

/** What takes as long as the files it copies or deletes, in milliseconds. */
private const val LONG = 10 * 60_000L

/** The pando of [host]: what it has as the phone last heard of it, and all it can be asked for. */
class MachineRepository(val host: String) {
	private val daemon = Daemon(host)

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

	/** What it takes long for, and why it did not do what it was asked: the last of it, as the user reads one at a time. */
	val messages = MutableSharedFlow<String>(extraBufferCapacity = 1, onBufferOverflow = BufferOverflow.DROP_OLDEST)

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

				"state", "hosts", "usage" -> {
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
	fun ask(block: suspend MachineRepository.() -> Unit) = tell { turn.withLock { block() } }

	/** Says [what] takes long, and runs [block] while the others go on. */
	fun ask(what: String, block: suspend MachineRepository.() -> Unit) {
		messages.tryEmit(what)
		tell { block() }
	}

	private fun tell(block: suspend () -> Unit) {
		scope.launch {
			try {
				block()
			} catch (e: IOException) {
				messages.tryEmit(e.reason())
			}
		}
	}

	/** The way to what session [id] draws, and to type into it. */
	fun session(id: String) = SessionRepository(id, daemon)

	suspend fun rename(session: Session, name: String) = change(session, "session.rename", "name" to name)

	suspend fun flag(session: Session, flagged: Boolean) = change(session, "session.flag", "flagged" to flagged)

	suspend fun wake(session: Session) = change(session, "session.wake")

	suspend fun sleep(session: Session) = change(session, "session.sleep")

	suspend fun kill(session: Session) = change(session, "session.kill", "exact" to true)

	/** Has [session] go on in another [profile]. */
	suspend fun setProfile(session: Session, profile: Profile) = change(session, "session.profile", "env" to JSONArray(profile.env))

	private suspend fun change(session: Session, method: String, vararg more: Pair<String, Any>) {
		daemon.call(method, json("id" to session.id, *more), patience = WAKING)
	}

	/** What [session] meets on its way to [host]. */
	suspend fun checkMove(session: Session, host: String, copy: Boolean): MoveCheck {
		val params = json("id" to session.id, "host" to host, "copy" to copy, "check" to true)
		val met = daemon.call("session.host", params, patience = WAKING).optJSONObject("result")

		return MoveCheck(met?.optJSONArray("blocks").strings(), met?.optJSONArray("warns").strings())
	}

	/** Moves [session] to [host], or has a [copy] go there. */
	suspend fun moveSession(session: Session, host: String, copy: Boolean) {
		daemon.call("session.host", json("id" to session.id, "host" to host, "copy" to copy), patience = LONG)
	}

	/** Starts what [run] says in [workspace] and returns the id of its session. */
	suspend fun newSession(workspace: Workspace, run: Run): String {
		val colored = machine?.sessions?.find { it.bg.isNotEmpty() } // the terminal the agents are set up for

		val params = json(
			"workspace" to workspace.path,
			"agent" to run.agent,
			"cmd" to run.command?.let(::JSONArray),
			"env" to run.profile?.let { JSONArray(it.env) },
			"fg" to colored?.fg,
			"bg" to colored?.bg,
		)

		val answer = daemon.call("session.new", params, patience = WAKING)

		return reading { answer.getJSONObject("result").getString("id") }
	}

	/** Makes a worktree of [project] on [branch], empty for a name pando picks. */
	suspend fun newWorktree(project: String, branch: String): Workspace {
		val answer = daemon.call("workspace.new", json("project" to project, "branch" to branch), patience = WAKING)

		return reading { Workspace(answer.getJSONObject("result")) }
	}

	/** The ids of the sessions in [checkouts], those of the Terminal panel too, but for the ones that end with another of them. */
	suspend fun sessionsIn(checkouts: List<String>): List<String> {
		val answer = daemon.call("session.list", JSONObject())

		return reading {
			val there = answer.optJSONArray("result").objects().filter { it.getString("workspace") in checkouts }
			val ids = there.map { it.getString("id") }

			there.filter { it.optString("parent") !in ids }.map { it.getString("id") }
		}
	}

	/** Deletes [worktree], and kills its [sessions] for that. */
	suspend fun deleteWorktree(worktree: Workspace, sessions: List<String>) = remove("workspace.remove", worktree.path, sessions)

	/** Closes [project], and kills its [sessions] for that. */
	suspend fun closeProject(project: String, sessions: List<String>) = remove("project.remove", project, sessions)

	/** Calls [method] to remove [path]. Its [sessions] are killed only where nothing else keeps it (killThen in internal/ui). */
	private suspend fun remove(method: String, path: String, sessions: List<String>) {
		suspend fun call() = daemon.call(method, json("path" to path), patience = LONG)

		val kept = try {
			call()
			false
		} catch (e: Refused) {
			if (!e.message.orEmpty().startsWith("kill the sessions in")) {
				throw e
			}

			true
		}

		kill(sessions)

		if (kept) {
			call()
		}
	}

	private suspend fun kill(ids: List<String>) {
		for (id in ids) {
			try {
				daemon.call("session.kill", json("id" to id, "exact" to true))
			} catch (e: Refused) {
				if (!e.message.orEmpty().startsWith("unknown session")) { // one that ended meanwhile is what was asked for
					throw e
				}
			}
		}
	}

	/** Pins the project at [paths] to the top of the list, or lets it go: among the pins as they are there now, since they are saved as a whole. */
	suspend fun pinProject(paths: List<String>, pinned: Boolean) {
		val answer = daemon.call("state.get", JSONObject())
		val others = reading { answer.getJSONObject("result").optJSONArray("spaces_pinned").strings() } - paths.toSet()

		daemon.call("state.set", json("spaces_pinned" to JSONArray(if (pinned) others + paths.first() else others)))
	}

	/** Puts [project] to the place [to] of the user's order. */
	suspend fun moveProject(project: String, to: Int) {
		daemon.call("project.move", json("path" to project, "to" to to))
	}

	/** The other machines it knows: its hosts, and those its Tailscale has. */
	suspend fun neighbors(): List<String> {
		val answer = daemon.call("host.find", json("names" to true))

		val found = reading {
			answer.optJSONArray("result").objects().filter { "Tailscale" in it.getString("from") && !it.optBoolean("offline") }
		}

		return machine?.setup?.hosts.orEmpty().map { it.name.substringAfter('@') } + found.map { it.getString("name") }
	}
}

/** What a new session runs: an [agent], in the [profile] it starts in and by its own [command] unless told others. */
data class Run(
	val agent: String,
	val profile: Profile? = null,
	val command: List<String>? = null,
)

/** What a session meets on its way to another machine: what [blocks] it, and what the user is to be told of. */
data class MoveCheck(val blocks: List<String>, val warns: List<String>)

private suspend fun Line.workspaces(): List<Workspace> {
	val answer = call("workspace.list")

	return reading { answer.optJSONArray("result").objects().map { Workspace(it) } }
}

private suspend fun Line.setup(): Setup = coroutineScope {
	val (state, hosts, about, usage) = listOf("state.get", "host.list", "ping", "usage.get").map { async { call(it) } }.awaitAll()

	reading {
		Setup(
			state = state.getJSONObject("result"),
			hosts = hosts.optJSONArray("result").objects().map { Host(it) },
			here = Here(
				home = about.getJSONObject("result").getString("home"),
				accounts = usage.getJSONObject("result").optJSONArray("accounts").objects().map { Account(it) },
			),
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
