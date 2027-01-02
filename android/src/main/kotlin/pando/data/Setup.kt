package pando.data

import org.json.JSONObject

/** A config an agent can run in, as the environment that picks it: none for its default. */
data class Profile(
	val name: String,
	val env: List<String>,
)

/** Another machine the daemon reaches, whose sessions are in its lists too. */
class Host(json: JSONObject) {
	val name: String = json.getString("name")
	val connected = json.getString("state") == "connected"
	val home: String = json.optString("home")

	val accounts = json.optJSONArray("accounts").objects().map { Account(it) }

	/** By agent, as the host's own daemon lists them. */
	val profiles = json.optJSONArray("accounts").objects().groupBy(
		{ it.getString("agent") },
		{ Profile(it.getString("name"), it.optJSONArray("env").strings()) },
	)
}

/** How the user has pando set up, by the [state] of state.get: with the [hosts] of host.list, and what [here] is of the daemon's own machine. */
class Setup(state: JSONObject, val hosts: List<Host>, private val here: Here) {
	val home = here.home
	val projects = state.optJSONArray("projects").strings()
	val folded = state.optJSONArray("spaces_folded").strings()
	val pinned = state.optJSONArray("spaces_pinned").strings()

	private val commands = state.optJSONObject("agents").commands()

	/** The agents a session can run, A to Z. The daemon does not say which are installed: one that is not says so when it is started. */
	val agents = commands.keys.filter { it != "shell" && it != "terminal" }.sorted()

	/** The name of the shell a terminal opens, empty where the daemon picks it. */
	val shell = state.optJSONObject("settings")?.optString("shell").orEmpty()
		.ifEmpty { commands["shell"]?.first().orEmpty() }
		.substringBefore(' ').substringAfterLast('/')

	/** The sign-ins of its own machine, none while the user has their limits off: what it has is then as old as that. */
	private val measured = here.accounts.takeIf { state.optJSONObject("settings")?.optBoolean("usage") == true }.orEmpty()

	/** What they are started by, which tells one typed into a terminal. */
	private val programs = (commands - TERMINALS).values.map { it.first().substringAfterLast('/') }

	/** By agent, what continues a conversation named to it, and so in another profile. */
	private val moves = state.optJSONObject("resume_id").commands()

	/** By agent, what brings its last conversation back. */
	val resume = state.optJSONObject("resume").commands() + moves.mapValues { it.value - "{id}" }

	/** By agent, the variables that pick its config. */
	private val variables = state.optJSONObject("resume_env").lists()
	private val profiles = profilesOf(state, home)

	/** By agent, the profile a new session of it starts in. */
	private val active = state.optJSONObject("active_profile").lists()

	/** Whether [session] is an agent's, or a terminal with one in front: what else draws in a terminal waits for nobody (harness in internal/ui). */
	fun harness(session: Session): Boolean = (session.agent in agents && session.agent !in TERMINALS) || session.program in programs

	/** The profiles of [agent] on [host], the one a new session starts in first. */
	fun profiles(agent: String, host: String): List<Profile> {
		if (host.isNotEmpty()) {
			return hosts.find { it.name == host }?.profiles?.get(agent).orEmpty()
		}

		val now = active[agent].orEmpty()

		return profiles[agent].orEmpty().ifEmpty { listOf(DEFAULT) }.sortedByDescending { it.env == now }
	}

	/** The sign-in [agent] spends in [profile] on [host]: the default's, where the profile picks no config of its own. Null where none is known. */
	fun account(agent: String, profile: Profile, host: String): Account? {
		val accounts = if (host.isEmpty()) measured else hosts.find { it.name == host }?.accounts.orEmpty()
		val own = profile.env.any { it.substringBefore('=') in variables[agent].orEmpty() }

		return accounts.find { it.agent == agent && it.env == profile.env }
			?: accounts.find { it.agent == agent && it.env.isEmpty() && !own }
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

/** The machine of the daemon: its [home] directory, and the [accounts] of usage.get. */
class Here(val home: String, val accounts: List<Account> = emptyList())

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
