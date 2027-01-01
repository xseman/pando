package pando

import org.json.JSONObject
import java.time.OffsetDateTime

/** What a session's mark says, those that wait for the user first (sessionState in internal/ui). */
enum class State(val label: String) {
	BLOCKED("Waiting for an answer"),
	LIMIT("Stopped at a limit"),
	EXITED("Exited"),
	DONE("Done"),
	FLAG("Flagged"),
	RUNNING("Working"),
	IDLE("Idle"),
	ASLEEP("Asleep"),
	;

	val waits get() = this <= FLAG
}

/** A checkout as workspace.list has it. */
data class Workspace(
	val path: String,
	val project: String,
	val branch: String,
) {
	constructor(json: JSONObject) : this(
		path = json.getString("path"),
		project = json.getString("project").substringAfterLast('/'),
		branch = json.optString("branch"),
	)
}

/** A session as session.list has it, in its [workspace]. */
data class Session(
	val id: String,
	val name: String,
	val agent: String,
	val workspace: Workspace,
	val state: State,
	val asleep: Boolean,
	val flagged: Boolean,
	val updated: Long,
	val fg: String,
	val bg: String,
) {
	val shell get() = agent == "shell"

	/** The machine it runs on, empty for the one the phone talks to. */
	val host get() = id.substringBefore(':', "")

	constructor(json: JSONObject, workspace: Workspace) : this(
		id = json.getString("id"),
		name = nameOf(json),
		agent = json.getString("agent"),
		workspace = workspace,
		state = stateOf(json),
		asleep = json.getString("status") == "asleep",
		flagged = json.optBoolean("flagged"),
		updated = json.optString("updated").ifEmpty { null }?.let { OffsetDateTime.parse(it).toInstant().toEpochMilli() } ?: 0,
		fg = json.optString("fg"),
		bg = json.optString("bg"),
	)
}

private fun nameOf(json: JSONObject): String {
	val title = json.optString("title").dropWhile { !it.isLetterOrDigit() } // the status glyph of the program

	return listOf(json.optString("name"), title, json.optString("program"), json.getString("agent")).first { it.isNotEmpty() }
}

private fun stateOf(json: JSONObject): State {
	val status = json.getString("status")
	val scheduled = json.has("schedules")

	return when {
		status == "blocked" -> State.BLOCKED
		status == "running" -> State.RUNNING
		status == "exited" -> State.EXITED
		status == "idle" && json.has("hit_limit") -> State.LIMIT
		status == "idle" && scheduled && !json.optBoolean("flagged") -> State.IDLE
		status == "idle" && json.optBoolean("attention") -> State.DONE
		json.optBoolean("flagged") -> State.FLAG
		status == "asleep" -> State.ASLEEP
		else -> State.IDLE
	}
}
