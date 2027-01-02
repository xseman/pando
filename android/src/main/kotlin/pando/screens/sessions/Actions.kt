package pando.screens.sessions

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import pando.components.Choice
import pando.components.Menu
import pando.components.Question
import pando.data.MachineRepository
import pando.data.Profile
import pando.data.Run
import pando.data.Session
import pando.data.SessionState
import pando.data.Workspace
import pando.data.hostOf

/** What can be done with a row of the list, as the menus of the TUI have it (items in internal/ui/agents.go), and what is asked first. */
class Actions(private val repository: MachineRepository, private val onOpen: (String) -> Unit) {
	var menu by mutableStateOf<Menu?>(null)
	var question by mutableStateOf<Question?>(null)

	/** It has told by the time one of its rows is touched. */
	private val machine get() = repository.machine!!
	private val setup get() = machine.setup

	fun of(session: Session): List<Choice> = buildList {
		choice("New session…") { start(session.workspace) }

		choice("Rename…") {
			question = Question("Rename ${session.name}", "Empty names it by what runs.", field = session.given, yes = "Rename") {
				repository.ask { rename(session, it) }
			}
		}

		choice(if (session.flagged) "Remove flag" else "Flag") { repository.ask { flag(session, !session.flagged) } }

		if (session.asleep) {
			choice("Wake") { repository.ask { wake(session) } }
		} else if (session.state != SessionState.EXITED) {
			choice("Sleep") {
				if (session.state == SessionState.RUNNING && session.works) {
					question = Question("Put ${session.name} to sleep?", "It is working: the turn stops, the conversation is kept.", yes = "Sleep") {
						repository.ask { sleep(session) }
					}
				} else {
					repository.ask { sleep(session) }
				}
			}
		}

		val profiles = setup.moves(session)

		if (profiles.isNotEmpty()) {
			choice("Move to profile…") {
				val offered = profiles.map { profile ->
					Choice(profile.name, account = setup.account(session.talks, profile, session.host), active = false) { move(session, profile) }
				}

				menu = Menu("Move ${session.name} to profile", offered)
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
				repository.ask { kill(session) }
			}
		}
	}

	fun of(worktree: Workspace) = Menu(worktree.name) {
		choice("New session…") { start(worktree) }
		choice("Resume…") { resume(worktree) }

		choice("Delete worktree…") {
			repository.ask {
				val ids = sessionsIn(listOf(worktree.path))
				val text = "Its checkout is removed, the branch stays.${killed(ids)}"

				question = Question("Delete worktree ${worktree.name}?", text, yes = "Delete") {
					repository.ask("Deleting ${worktree.name}…") { deleteWorktree(worktree, ids) }
				}
			}
		}
	}

	/** The menu of [project], which goes up and down among those [onTop] of this machine. */
	fun of(project: TreeItem.Project, onTop: List<String>): Menu {
		val shared = project.part || project.paths.size > 1
		val name = if (shared) "${project.name} on ${hostOf(project.path).ifEmpty { repository.host }}" else project.name
		val checkouts = machine.workspaces.filter { it.project == project.path }
		val at = onTop.indexOf(project.path)

		return Menu(name) {
			choice("New session…") { start(project.path) }
			choice("Resume…") { resume(checkouts.find { it.main } ?: Workspace(project.path, project.path)) }
			choice("New worktree…") { branch(project.path) }

			if (!project.part) {
				choice(if (project.pinned) "Unpin" else "Pin") { repository.ask { pinProject(project.paths, !project.pinned) } }
			}

			if (at > 0) {
				choice("Move up") { repository.ask { moveProject(project.path, setup.projects.indexOf(onTop[at - 1])) } }
			}

			if (at in 0..<onTop.lastIndex) {
				choice("Move down") { repository.ask { moveProject(project.path, setup.projects.indexOf(onTop[at + 1])) } }
			}

			choice("Close project…") {
				repository.ask {
					val ids = sessionsIn(checkouts.map { it.path })
					val text = "It leaves the list, nothing on disk changes.${killed(ids)}"

					question = Question("Close project $name?", text, yes = "Close") {
						repository.ask("Closing $name…") { closeProject(project.path, ids) }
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

		menu = Menu("New session in ${project.substringAfterLast('/')}", choices + Choice("New worktree…", apart = true) { branch(project) })
	}

	/** Asks what a new session in [workspace] runs: an agent in one of its profiles, or a terminal. */
	fun start(workspace: Workspace) {
		val agents = agentsFor(workspace, setup.agents, commands = emptyMap())
		val terminal = Choice("terminal", note = setup.shell, apart = true) { start(workspace, Run("shell")) }

		menu = Menu("New session in ${placeOf(workspace)}", agents + terminal)
	}

	/** Asks which agent goes on with its last conversation in [workspace], or shows the ones it had there. */
	private fun resume(workspace: Workspace) {
		val agents = agentsFor(workspace, setup.agents.filter { it in setup.resume }, setup.resume)

		menu = Menu("Resume in ${placeOf(workspace)}", agents)
	}

	/** What [workspace] goes by where nothing around tells its project: a project's own checkout by that. */
	private fun placeOf(workspace: Workspace): String = if (workspace.main) workspace.projectName else workspace.name

	/**
	 * The [agents], the one started last first, each to run what [commands] have for it, else its usual one.
	 * One with profiles starts in its active one, and has them all behind its name (agentItem in internal/ui).
	 */
	private fun agentsFor(workspace: Workspace, agents: List<String>, commands: Map<String, List<String>>): List<Choice> {
		val last = machine.sessions.groupBy { it.agent }.mapValues { (_, sessions) -> sessions.maxOf { it.created } }

		return agents.sortedByDescending { last[it] ?: 0 }.map { agent ->
			val profiles = setup.profiles(agent, hostOf(workspace.path))

			if (profiles.size < 2 || hostOf(workspace.path).isNotEmpty()) { // the daemon of a host picks the profile there
				return@map Choice(agent) { start(workspace, Run(agent, command = commands[agent])) }
			}

			fun start(profile: Profile) = start(workspace, Run(agent, profile, commands[agent]))

			val offered = profiles.map { profile ->
				Choice(profile.name, account = setup.account(agent, profile, host = ""), active = profile == profiles.first()) { start(profile) }
			}

			Choice(agent, note = profiles.first().name, more = Menu("$agent in ${placeOf(workspace)}", offered)) {
				start(profiles.first())
			}
		}
	}

	/** Starts a session in [workspace] and shows it. */
	private fun start(workspace: Workspace, run: Run) {
		repository.ask { onOpen(newSession(workspace, run)) }
	}

	private fun branch(project: String) {
		question = Question("New worktree", "Its branch. Empty picks a name.", field = "", yes = "Create") { name ->
			repository.ask { start(newWorktree(project, name)) }
		}
	}

	private fun killed(ids: List<String>): String = when (ids.size) {
		0 -> ""
		1 -> " Its session is killed."
		else -> " Its ${ids.size} sessions are killed."
	}

	private fun move(session: Session, profile: Profile) {
		repository.ask("Moving ${session.name} to ${profile.name}…") { setProfile(session, profile) }
	}

	/** The machines [session] can go to, by name and as the daemon names them: the connected hosts, or back to its own. */
	private fun machinesFor(session: Session): List<Pair<String, String>> {
		val connected = setup.hosts.filter { it.connected }.map { it.name }

		return when (session.host) {
			"" -> connected.map { it to it }
			in connected -> listOf(repository.host to "local")
			else -> emptyList()
		}
	}

	/** Moves [session] to a [machine] of machinesFor, or has a [copy] go there, once what that meets is fine with the user (moveHost in internal/ui). */
	private fun carry(session: Session, machine: Pair<String, String>, copy: Boolean) {
		val (name, host) = machine
		val (verb, doing) = if (copy) "Copy" to "Copying" else "Move" to "Moving"

		fun go() = repository.ask("$doing ${session.name} to $name…") { moveSession(session, host, copy) }

		repository.ask("Checking $name…") {
			val (blocks, warns) = checkMove(session, host, copy)

			when {
				blocks.isNotEmpty() -> question = Question("${session.name} cannot go to $name", blocks.joinToString("\n\n"), yes = "OK") {}
				warns.isNotEmpty() -> question = Question("$verb ${session.name} to $name?", warns.joinToString("\n\n"), yes = verb) { go() }
				else -> go()
			}
		}
	}
}

private fun MutableList<Choice>.choice(label: String, run: () -> Unit) {
	add(Choice(label, run = run))
}
