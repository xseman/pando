package pando

import org.json.JSONArray
import org.json.JSONObject

/** A config an agent can run in, as the environment that picks it: none for its default. */
data class Profile(
	val name: String,
	val env: List<String>,
)

/** Another machine the daemon reaches, whose sessions are in its lists too. */
class Host(
	val name: String,
	val connected: Boolean,
	val home: String,
	/** By agent, as the host's own daemon lists them. */
	val profiles: Map<String, List<Profile>> = emptyMap(),
) {
	constructor(json: JSONObject) : this(
		name = json.getString("name"),
		connected = json.getString("state") == "connected",
		home = json.optString("home"),
		profiles = json.optJSONArray("accounts").objects().groupBy(
			{ it.getString("agent") },
			{ Profile(it.getString("name"), it.optJSONArray("env").strings()) },
		),
	)
}

/** How the user has pando set up: state.get, and the [hosts] of host.list. */
class Setup(
	val projects: List<String> = emptyList(),
	val folded: List<String> = emptyList(),
	val pinned: List<String> = emptyList(),
	val hosts: List<Host> = emptyList(),
	/** The home directory of the daemon's machine. */
	val home: String = "",
	/** The agents a session can run, A to Z. The daemon does not say which are installed: one that is not says so when it is started. */
	val agents: List<String> = emptyList(),
	/** What they are started by, which tells one typed into a terminal. */
	private val programs: Set<String> = emptySet(),
	/** By agent, what brings its last conversation back. */
	val resume: Map<String, List<String>> = emptyMap(),
	/** The agents that continue a conversation named to them, and so in another profile. */
	private val moves: Set<String> = emptySet(),
	/** By agent, the variables that pick its config. */
	private val variables: Map<String, List<String>> = emptyMap(),
	private val profiles: Map<String, List<Profile>> = emptyMap(),
	/** By agent, the profile a new session of it starts in. */
	private val active: Map<String, List<String>> = emptyMap(),
) {
	constructor(state: JSONObject, hosts: List<Host>, home: String) : this(
		projects = state.optJSONArray("projects").strings(),
		folded = state.optJSONArray("spaces_folded").strings(),
		pinned = state.optJSONArray("spaces_pinned").strings(),
		hosts = hosts,
		home = home,
		agents = state.optJSONObject("agents").commands().keys.filter { it != "shell" && it != "terminal" }.sorted(),
		programs = state.optJSONObject("agents").commands().filterKeys { it !in TERMINALS }.values.map { it.first().substringAfterLast('/') }.toSet(),
		resume = state.optJSONObject("resume").commands() + state.optJSONObject("resume_id").commands().mapValues { it.value - "{id}" },
		moves = state.optJSONObject("resume_id").commands().keys,
		variables = state.optJSONObject("resume_env").lists(),
		profiles = profilesOf(state, home),
		active = state.optJSONObject("active_profile").lists(),
	)

	/** Whether [session] is an agent's, or a terminal with one in front: what else draws in a terminal waits for nobody (harness in internal/ui). */
	fun harness(session: Session): Boolean = session.agent in agents && session.agent !in TERMINALS || session.program in programs

	/** The profiles of [agent] on [host], the one a new session starts in first. */
	fun profiles(agent: String, host: String): List<Profile> {
		if (host.isNotEmpty()) {
			return hosts.find { it.name == host }?.profiles?.get(agent).orEmpty()
		}

		val now = active[agent].orEmpty()

		return profiles[agent].orEmpty().ifEmpty { listOf(DEFAULT) }.sortedByDescending { it.env == now }
	}

	/** The profile [session] runs in, null for its agent's default or one of no name. */
	fun profileOf(session: Session): Profile? = profiles(session.talks, session.host).find { it.env.isNotEmpty() && it.env.sorted() == configOf(session) }

	/** The other profiles [session] can go on in, none when its agent cannot take the conversation there. */
	fun moves(session: Session): List<Profile> {
		if (session.talks !in moves) {
			return emptyList()
		}

		return profiles(session.talks, session.host).filter { it.env.sorted() != configOf(session) }
	}

	/** What [session] has of the variables that pick its agent's config, or what its conversation is in (runsWith in internal/ui). */
	private fun configOf(session: Session): List<String> {
		val named = profiles(session.talks, session.host).flatMap { it.env }.map { it.substringBefore('=') }
		val keys = named + variables[session.talks].orEmpty()

		return session.env.filter { it.substringBefore('=') in keys }.ifEmpty { session.talksIn }.sorted()
	}
}

private val DEFAULT = Profile("default", emptyList())

/** The agents that are none (plainTerms in internal/ui). */
private val TERMINALS = setOf("shell", "terminal", "browser")

/** By agent: its default, those the user named, then the configs pando saw it run in (profiles in internal/ui). */
private fun profilesOf(state: JSONObject, home: String): Map<String, List<Profile>> {
	val named = state.optJSONObject("settings")?.optJSONObject("profiles")
	val seen = state.optJSONObject("seen_env")
	val agents = named?.keys().orEmpty() + seen?.keys().orEmpty()

	return agents.associateWith { agent ->
		val own = named?.optJSONObject(agent).lists().toSortedMap().map { (name, env) -> Profile(name, env.map { it.replace("=~/", "=$home/") }) }
		val profiles = (listOf(DEFAULT) + own).toMutableList()

		for (env in seen?.optJSONArray(agent).arrays().map { it.strings() }) {
			if (profiles.none { it.env == env }) {
				profiles += Profile(configName(agent, env.first().substringAfter('='), profiles.map { it.name }), env)
			}
		}

		profiles
	}
}

/** What the config directory [dir] of [agent] goes by: work for ~/.claude-work, its own name where that is one of [taken] (ConfigName in internal/proto). */
private fun configName(agent: String, dir: String, taken: List<String>): String {
	val base = dir.substringAfterLast('/')
	val short = base.removePrefix(".").removePrefix("$agent-")

	return if (short.isEmpty() || short in taken) base else short
}

private fun Iterator<String>?.orEmpty(): Set<String> = this?.asSequence().orEmpty().toSet()

private fun JSONObject?.lists(): Map<String, List<String>> = this?.keys().orEmpty().associateWith { this?.optJSONArray(it).strings() }

/** Those of them that run something: an empty one is how the user has none. */
private fun JSONObject?.commands(): Map<String, List<String>> = lists().filterValues { it.isNotEmpty() }

fun JSONArray?.strings(): List<String> = List(this?.length() ?: 0) { this!!.getString(it) }

private fun JSONArray?.arrays(): List<JSONArray> = List(this?.length() ?: 0) { this!!.getJSONArray(it) }
