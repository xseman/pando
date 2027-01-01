package pando

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.io.IOException

/** The pando of [host] as the phone last heard of it. */
class Remote(val host: String) {
	private val daemon = Daemon(host)
	private val line = Line(daemon)
	private val stale = Channel<Unit>(Channel.CONFLATED) // once for all that changed while it asked

	/** Null until it told them. */
	var sessions by mutableStateOf<List<Session>?>(null)
		private set

	/** Why it is out of reach, null when it is not. */
	var lost by mutableStateOf<String?>(null)
		private set

	/** Keeps [sessions] as they are there, connecting again whenever that breaks. */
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

	private suspend fun listen() = coroutineScope {
		var moved = true
		var workspaces = emptyMap<String, Workspace>()

		launch {
			for (change in stale) {
				if (moved) {
					moved = false
					workspaces = line.workspaces()
				}

				sessions = line.sessions(workspaces)
				lost = null
			}
		}

		launch {
			while (true) {
				delay(15_000)
				line.call("ping") // nothing else tells that the machine fell asleep
			}
		}

		daemon.events().collect { event ->
			when (event.kind) {
				"sessions" -> stale.send(Unit)

				"connected", "workspaces" -> {
					moved = true
					stale.send(Unit)
				}
			}
		}
	}
}

private suspend fun Line.workspaces(): Map<String, Workspace> {
	val answer = call("workspace.list")
	val list = reading { answer.optJSONArray("result").objects().map { Workspace(it) } }

	return list.associateBy { it.path }
}

/** The sessions of Sessions in the TUI: the shells of its Terminal panel belong to a screen the phone has not. */
private suspend fun Line.sessions(workspaces: Map<String, Workspace>): List<Session> {
	val answer = call("session.list")

	return reading {
		answer.optJSONArray("result").objects().filter { it.getString("agent") != "terminal" }.map { json ->
			val path = json.getString("workspace")

			Session(json, workspaces[path] ?: Workspace(path, path.substringAfterLast('/'), branch = ""))
		}
	}
}
