package pando

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import org.json.JSONArray
import org.json.JSONObject

/** What takes as long as the files it copies or deletes, in milliseconds. */
private const val LONG = 10 * 60_000L

/** What a menu offers, with a [note] that tells it from its like. */
class Choice(
	val label: String,
	val note: String = "",
	val run: () -> Unit,
)

class Menu(val title: String, val choices: List<Choice>) {
	constructor(title: String, offer: MutableList<Choice>.() -> Unit) : this(title, buildList(offer))
}

private fun MutableList<Choice>.choice(label: String, run: () -> Unit) {
	add(Choice(label, run = run))
}

/** What to answer with [yes], and with a text where there is a [field], which starts as that. */
class Question(
	val title: String,
	val text: String = "",
	val field: String? = null,
	val yes: String,
	val onYes: (String) -> Unit,
)

/** What can be done with a row of the list, as the menus of the TUI have it (items in internal/ui/agents.go), and what is asked first. */
class Actions(private val remote: Remote, private val onOpen: (String) -> Unit) {
	var menu by mutableStateOf<Menu?>(null)
	var question by mutableStateOf<Question?>(null)

	/** It has told by the time one of its rows is touched. */
	private val machine get() = remote.machine!!
	private val setup get() = machine.setup

	fun of(session: Session): List<Choice> = buildList {
		fun tell(method: String, vararg more: Pair<String, Any>) {
			remote.ask { it.call(method, json("id" to session.id, *more), patience = WAKING) }
		}

		choice("New session…") { start(session.workspace) }

		choice("Rename…") {
			question = Question("Rename ${session.name}", "Empty names it by what runs.", field = session.given, yes = "Rename") {
				tell("session.rename", "name" to it)
			}
		}

		choice(if (session.flagged) "Remove flag" else "Flag") { tell("session.flag", "flagged" to !session.flagged) }

		if (session.asleep) {
			choice("Wake") { tell("session.wake") }
		} else if (session.state != State.EXITED) {
			choice("Sleep") {
				if (session.state == State.RUNNING && session.works) {
					question = Question("Put ${session.name} to sleep?", "It is working: the turn stops, the conversation is kept.", yes = "Sleep") {
						tell("session.sleep")
					}
				} else {
					tell("session.sleep")
				}
			}
		}

		val profiles = setup.moves(session)

		if (profiles.isNotEmpty()) {
			choice("Move to profile…") {
				menu = Menu("Move ${session.name} to profile", profiles.map { Choice(it.name) { move(session, it) } })
			}
		}

		val machines = machinesFor(session)

		if (machines.isNotEmpty()) {
			for ((verb, copy) in listOf("Move" to false, "Copy" to true)) {
				choice("$verb to machine…") {
					menu = Menu("$verb ${session.name} to machine", machines.map { Choice(it.first) { carry(session, it, copy) } })
				}
			}
		}

		choice("Kill…") {
			question = Question("Kill ${session.name}?", "Its program ends. Its files stay.", yes = "Kill") {
				tell("session.kill", "exact" to true)
			}
		}
	}

	fun of(worktree: Workspace) = Menu(worktree.name) {
		choice("New session…") { start(worktree) }
		choice("Resume…") { resume(worktree) }

		choice("Delete worktree…") {
			remote.ask { daemon ->
				val ids = sessionsIn(listOf(worktree.path), daemon)
				val text = "Its checkout is removed, the branch stays.${killed(ids)}"

				question = Question("Delete worktree ${worktree.name}?", text, yes = "Delete") {
					remote.ask("Deleting ${worktree.name}…") {
						kill(ids, it)
						it.call("workspace.remove", json("path" to worktree.path), patience = LONG)
					}
				}
			}
		}
	}

	/** The menu of [project], which goes up and down among those [onTop] of this machine. */
	fun of(project: Row.Project, onTop: List<String>): Menu {
		val shared = project.part || project.paths.size > 1
		val name = if (shared) "${project.name} on ${hostOf(project.path).ifEmpty { remote.host }}" else project.name
		val checkouts = machine.workspaces.filter { it.project == project.path }
		val at = onTop.indexOf(project.path)

		return Menu(name) {
			choice("New session…") { start(project.path) }
			choice("Resume…") { resume(checkouts.find { it.main } ?: Workspace(project.path, project.path)) }
			choice("New worktree…") { branch(project.path) }

			if (!project.part) {
				choice(if (project.pinned) "Unpin" else "Pin") { pin(project) }
			}

			if (at > 0) {
				choice("Move up") { move(project.path, onTop[at - 1]) }
			}

			if (at in 0..<onTop.lastIndex) {
				choice("Move down") { move(project.path, onTop[at + 1]) }
			}

			choice("Close project…") {
				remote.ask { daemon ->
					val ids = sessionsIn(checkouts.map { it.path }, daemon)
					val text = "It leaves the list, nothing on disk changes.${killed(ids)}"

					question = Question("Close project $name?", text, yes = "Close") {
						remote.ask("Closing $name…") {
							kill(ids, it)
							it.call("project.remove", json("path" to project.path), patience = LONG)
						}
					}
				}
			}
		}
	}

	/** Asks in which worktree of [project] a new session starts, where there is a choice. */
	fun start(project: String) {
		val checkouts = machine.workspaces.filter { it.project == project }.sortedByDescending { it.main }

		if (checkouts.size == 1) {
			start(checkouts.single())

			return
		}

		val choices = checkouts.map { Choice(it.name, note = if (it.main) "checkout" else "") { start(it) } }

		menu = Menu("New session in ${project.substringAfterLast('/')}", choices + Choice("New worktree…") { branch(project) })
	}

	/** Asks what a new session in [workspace] runs: an agent in one of its profiles, or a terminal. */
	fun start(workspace: Workspace) {
		val agents = agentsFor(workspace, setup.agents, commands = emptyMap())
		val terminal = Choice("terminal") { start(workspace, json("agent" to "shell")) }

		menu = Menu("New session in ${placeOf(workspace)}", agents + terminal)
	}

	/** Asks which agent goes on with its last conversation in [workspace], or shows the ones it had there. */
	private fun resume(workspace: Workspace) {
		val agents = agentsFor(workspace, setup.agents.filter { it in setup.resume }, setup.resume)

		menu = Menu("Resume in ${placeOf(workspace)}", agents)
	}

	/** What [workspace] goes by where nothing around tells its project: a project's own checkout by that. */
	private fun placeOf(workspace: Workspace): String = if (workspace.main) workspace.projectName else workspace.name

	/** The [agents] with their profiles, the one started last first, each to run what [commands] have for it, else its usual one. */
	private fun agentsFor(workspace: Workspace, agents: List<String>, commands: Map<String, List<String>>): List<Choice> {
		val last = machine.sessions.groupBy { it.agent }.mapValues { (_, sessions) -> sessions.maxOf { it.created } }

		return agents.sortedByDescending { last[it] ?: 0 }.flatMap { agent ->
			val profiles = setup.profiles(agent, hostOf(workspace.path))
			val cmd = commands[agent]?.let(::JSONArray)

			if (profiles.size < 2 || hostOf(workspace.path).isNotEmpty()) { // the daemon of a host picks the profile there
				return@flatMap listOf(Choice(agent) { start(workspace, json("agent" to agent, "cmd" to cmd)) })
			}

			profiles.map {
				Choice(agent, note = it.name) { start(workspace, json("agent" to agent, "cmd" to cmd, "env" to JSONArray(it.env))) }
			}
		}
	}

	/** Starts a session in [workspace] with the [spec] of session.new, in which what is null is as usual, and shows it. */
	private fun start(workspace: Workspace, spec: JSONObject) {
		val colored = machine.sessions.find { it.bg.isNotEmpty() } // the terminal the agents are set up for

		spec.put("workspace", workspace.path).put("fg", colored?.fg).put("bg", colored?.bg)

		remote.ask {
			val answer = it.call("session.new", spec, patience = WAKING)

			onOpen(reading { answer.getJSONObject("result").getString("id") })
		}
	}

	private fun branch(project: String) {
		question = Question("New worktree", "Its branch. Empty picks a name.", field = "", yes = "Create") { name ->
			remote.ask {
				val answer = it.call("workspace.new", json("project" to project, "branch" to name), patience = WAKING)

				start(reading { Workspace(answer.getJSONObject("result")) })
			}
		}
	}

	/** Pins [project] to the top of the list, or lets it go: among the pins as they are there now, since they are saved as a whole. */
	private fun pin(project: Row.Project) {
		remote.ask {
			val answer = it.call("state.get", JSONObject())
			val pins = reading { answer.getJSONObject("result").optJSONArray("spaces_pinned").strings() } - project.paths.toSet()

			it.call("state.set", json("spaces_pinned" to JSONArray(if (project.pinned) pins else pins + project.path)))
		}
	}

	/** Puts [project] where [other] is now. */
	private fun move(project: String, other: String) {
		remote.ask { it.call("project.move", json("path" to project, "to" to setup.projects.indexOf(other))) }
	}

	/** The sessions in [checkouts], those of the Terminal panel too, but for the ones that end with another of them. */
	private suspend fun sessionsIn(checkouts: List<String>, daemon: Daemon): List<String> {
		val answer = daemon.call("session.list", JSONObject())

		return reading {
			val there = answer.optJSONArray("result").objects().filter { it.getString("workspace") in checkouts }
			val ids = there.map { it.getString("id") }

			there.filter { it.optString("parent") !in ids }.map { it.getString("id") }
		}
	}

	private fun killed(ids: List<String>): String = when (ids.size) {
		0 -> ""
		1 -> " Its session is killed."
		else -> " Its ${ids.size} sessions are killed."
	}

	/** Kills the sessions [ids], which keep a worktree and a project from going. */
	private suspend fun kill(ids: List<String>, daemon: Daemon) {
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

	/** Has [session] go on in another [profile]. */
	private fun move(session: Session, profile: Profile) {
		remote.ask("Moving ${session.name} to ${profile.name}…") {
			it.call("session.profile", json("id" to session.id, "env" to JSONArray(profile.env)), patience = WAKING)
		}
	}

	/** The machines [session] can go to, by name and as session.host names them: the connected hosts, or back to the daemon's own. */
	private fun machinesFor(session: Session): List<Pair<String, String>> {
		val connected = setup.hosts.filter { it.connected }.map { it.name }

		return when (session.host) {
			"" -> connected.map { it to it }
			in connected -> listOf(remote.host to "local")
			else -> emptyList()
		}
	}

	/** Moves [session] to a [machine] of machinesFor, or has a [copy] go there, once what that meets is fine with the user (moveHost in internal/ui). */
	private fun carry(session: Session, machine: Pair<String, String>, copy: Boolean) {
		val (name, host) = machine
		val (verb, doing) = if (copy) "Copy" to "Copying" else "Move" to "Moving"
		val params = json("id" to session.id, "host" to host, "copy" to copy)

		fun go() = remote.ask("$doing ${session.name} to $name…") { it.call("session.host", params, patience = LONG) }

		remote.ask("Checking $name…") {
			val answer = it.call("session.host", JSONObject(params.toString()).put("check", true), patience = WAKING)
			val met = answer.optJSONObject("result")
			val blocks = met?.optJSONArray("blocks").strings()
			val warns = met?.optJSONArray("warns").strings()

			when {
				blocks.isNotEmpty() -> question = Question("${session.name} cannot go to $name", blocks.joinToString("\n\n"), yes = "OK") {}
				warns.isNotEmpty() -> question = Question("$verb ${session.name} to $name?", warns.joinToString("\n\n"), yes = verb) { go() }
				else -> go()
			}
		}
	}
}

/** What [actions] ask, over all else. */
@Composable
fun Asked(actions: Actions) {
	actions.menu?.let { menu ->
		Sheet(menu, onDismiss = { actions.menu = null })
	}

	actions.question?.let { question ->
		key(question) {
			Dialog(question, onDismiss = { actions.question = null })
		}
	}
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Sheet(menu: Menu, onDismiss: () -> Unit) {
	ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)) {
		Text(
			text = menu.title,
			style = MaterialTheme.typography.titleMedium,
			modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 8.dp),
		)

		LazyColumn {
			items(menu.choices) { choice ->
				ListItem(
					onClick = {
						onDismiss()
						choice.run() // which may ask on
					},
					colors = ListItemDefaults.colors(containerColor = Color.Transparent),
				) {
					Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
						Text(choice.label)
						Text(choice.note, color = MaterialTheme.colorScheme.onSurfaceVariant)
					}
				}
			}
		}
	}
}

@Composable
private fun Dialog(question: Question, onDismiss: () -> Unit) {
	val start = question.field.orEmpty()
	val answer = rememberTextFieldState(start, TextRange(0, start.length))
	val focus = remember { FocusRequester() }

	fun yes() {
		onDismiss()
		question.onYes(answer.text.toString().trim())
	}

	AlertDialog(
		onDismissRequest = onDismiss,
		title = { Text(question.title) },
		text = {
			if (question.field == null) {
				Text(question.text, Modifier.verticalScroll(rememberScrollState()))
			} else {
				OutlinedTextField(
					state = answer,
					supportingText = { Text(question.text) },
					lineLimits = TextFieldLineLimits.SingleLine,
					keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Done), // names: nothing to correct
					onKeyboardAction = { yes() },
					modifier = Modifier.focusRequester(focus),
				)

				LaunchedEffect(Unit) {
					focus.requestFocus()
				}
			}
		},
		dismissButton = {
			TextButton(onClick = onDismiss) {
				Text("Cancel")
			}
		},
		confirmButton = {
			TextButton(onClick = ::yes) {
				Text(question.yes)
			}
		},
	)
}
