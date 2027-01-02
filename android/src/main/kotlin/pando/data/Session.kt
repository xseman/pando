package pando.data

import androidx.compose.runtime.Immutable
import org.json.JSONObject
import java.time.Instant
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

/** What a session's [mark] says, in the TUI's order of how much it wants the user (sessionState, sessionGlyph and sessionRank in internal/ui). */
enum class SessionState(val label: String, val mark: String) {
	BLOCKED("Waiting for an answer", "×"),
	LIMIT("Stopped at a limit", "⊘"),
	RUNNING("Working", "⠴"),
	DONE("Done", "✓"),
	FLAG("Flagged", "◆"),
	WATCH("Between its runs", "∞"),
	IDLE("Idle", "○"),
	EXITED("Exited", "✕"),
	ASLEEP("Asleep", "◌"),
	;

	/** Whether its row is tinted, as the user has something to do or to see there. */
	val calls get() = this in setOf(BLOCKED, LIMIT, DONE, FLAG, EXITED)
}

/** The host [name], a path's or a session's, is on, empty for the machine the phone talks to (SplitHost in internal/proto). */
fun hostOf(name: String): String = ON_HOST.find(name)?.groupValues?.get(1).orEmpty()

private val ON_HOST = Regex("^([A-Za-z0-9._@-]{2,}):[^ ]")

/** A checkout as workspace.list has it. */
@Immutable
data class Workspace(
	val path: String,
	val project: String,
	val branch: String = "",
	val main: Boolean = false,
	val parent: String = "",
	val origin: String = "",
) {
	val name get() = branch.ifEmpty { path.substringAfterLast('/') }
	val projectName get() = project.ifEmpty { path }.substringAfterLast('/')

	constructor(json: JSONObject) : this(
		path = json.getString("path"),
		project = json.getString("project"),
		branch = json.optString("branch"),
		main = json.optBoolean("main"),
		parent = json.optString("parent"),
		origin = json.optString("origin"),
	)
}

/** A session as session.list has it, in its [workspace]. */
@Immutable
data class Session(
	val id: String,
	val name: String,
	val agent: String,
	val workspace: Workspace,
	val state: SessionState,
	/** The name the user gave it, empty for none. */
	val given: String = "",
	/** What runs in front there, empty for unknown. */
	val program: String = "",
	val asleep: Boolean = false,
	val flagged: Boolean = false,
	/** Whether it ended and nobody saw that yet. */
	val unseen: Boolean = false,
	/** Whether it works on a command its agent left running. */
	val commands: Boolean = false,
	val created: Long = 0,
	val updated: Long = 0,
	val exit: Int = 0,
	/** When the limit it stopped at is over, 0 for unknown. */
	val resets: Long = 0,
	/** How its agent asks for permission, empty for the usual way. */
	val mode: String = "",
	/** The agent whose conversation it has open, empty for none, and the config that is in. */
	val talks: String = "",
	val talksIn: List<String> = emptyList(),
	val env: List<String> = emptyList(),
	/** What its agent has started, subagents and recurring jobs. */
	val started: List<String> = emptyList(),
	val fg: String = "",
	val bg: String = "",
) {
	val shell get() = agent == "shell"
	val host get() = hostOf(id)

	/** How much it wants the user, the least for the most: by its state, a flag and an exit nobody saw as much as what is done. */
	val rank get() = if (state == SessionState.FLAG || (unseen && state == SessionState.EXITED)) SessionState.DONE.ordinal else state.ordinal

	/** Whether something runs in it, which a shell at its prompt reads as too. */
	val works get() = !shell || (program.isNotEmpty() && program !in SHELLS)

	constructor(json: JSONObject, workspace: Workspace) : this(
		id = json.getString("id"),
		name = nameOf(json),
		agent = json.getString("agent"),
		workspace = workspace,
		state = stateOf(json),
		given = json.optString("name"),
		program = json.optString("program"),
		asleep = json.getString("status") == "asleep",
		flagged = json.optBoolean("flagged"),
		unseen = json.optBoolean("attention"),
		commands = json.optBoolean("shell"),
		created = timeOf(json.optString("created")),
		updated = timeOf(json.optString("updated")),
		exit = json.optInt("exit_code"),
		resets = timeOf(json.optJSONObject("hit_limit")?.optString("resets").orEmpty()),
		mode = json.optString("mode").takeIf { it != "bypass" }.orEmpty(),
		talks = json.optJSONObject("conversation")?.optString("agent").orEmpty(),
		talksIn = json.optJSONObject("conversation")?.optJSONArray("env").strings(),
		env = json.optJSONArray("env").strings(),
		started = startedOf(json),
		fg = json.optString("fg"),
		bg = json.optString("bg"),
	)

	/** What its row ends in: its state, or how long it has rested. */
	fun word(now: Long): String = when (state) {
		SessionState.BLOCKED -> "input"
		SessionState.LIMIT -> "limit ${clock(resets, now)}".trim()
		SessionState.EXITED -> "exit $exit"
		SessionState.DONE, SessionState.FLAG, SessionState.WATCH -> state.name.lowercase()
		SessionState.RUNNING -> if (commands) "shell" else "running"
		SessionState.IDLE, SessionState.ASLEEP -> age(updated, now)
	}
}

/** The shells of a terminal, whose name says nothing (shells in internal/ui). */
private val SHELLS = setOf("bash", "zsh", "fish", "sh", "dash", "ksh", "tcsh", "nu", "elvish", "xonsh")

internal fun timeOf(text: String): Long = if (text.isEmpty()) 0 else OffsetDateTime.parse(text).toInstant().toEpochMilli()

/** What the TUI calls it too (fullName in internal/ui). */
private fun nameOf(json: JSONObject): String {
	val name = json.optString("name")
	val agent = json.getString("agent")
	val program = json.optString("program")
	val title = json.optString("title").dropWhile { !it.isLetterOrDigit() }.trim() // the status glyph of the program

	return when {
		name.isNotEmpty() -> name
		agent == "browser" -> title.ifEmpty { agent }
		program.isNotEmpty() && program !in SHELLS -> title.ifEmpty { program }
		else -> agent
	}
}

private fun stateOf(json: JSONObject): SessionState {
	val status = json.getString("status")
	val scheduled = json.optJSONArray("schedules") != null

	return when {
		status == "blocked" -> SessionState.BLOCKED
		status == "running" -> SessionState.RUNNING
		status == "exited" -> SessionState.EXITED
		status == "idle" && json.has("hit_limit") -> SessionState.LIMIT
		status == "idle" && scheduled && !json.optBoolean("flagged") -> SessionState.WATCH
		status == "idle" && json.optBoolean("attention") -> SessionState.DONE
		json.optBoolean("flagged") -> SessionState.FLAG
		status == "asleep" -> SessionState.ASLEEP
		else -> SessionState.IDLE
	}
}

private fun startedOf(json: JSONObject): List<String> {
	val subagents = json.optJSONArray("subagents").objects().map { "↪ ${it.getString("type")} · ${it.optString("description")}" }
	val jobs = json.optJSONArray("schedules").objects().map { "∞ ${it.getString("every")} · ${it.optString("prompt").lineSequence().first()}" }

	return subagents + jobs
}

/** The [time] by the clock when it comes within a day of [now], its date when later, nothing for 0. */
private fun clock(time: Long, now: Long): String {
	if (time == 0L) {
		return ""
	}

	val form = if (time - now < 24 * 60 * 60_000) "HH:mm" else "MMM d"

	return DateTimeFormatter.ofPattern(form, Locale.ENGLISH).withZone(ZoneId.systemDefault()).format(Instant.ofEpochMilli(time))
}

/** How long before [now] the [time] was, in its largest whole unit: now, 12m, 3h, 6d, 5w. */
private fun age(time: Long, now: Long): String {
	val minutes = (now - time) / 60_000

	return when {
		time == 0L -> ""
		minutes < 1 -> "now"
		minutes < 60 -> "${minutes}m"
		minutes < 24 * 60 -> "${minutes / 60}h"
		minutes < 7 * 24 * 60 -> "${minutes / (24 * 60)}d"
		else -> "${minutes / (7 * 24 * 60)}w"
	}
}
