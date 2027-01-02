package pando.data

import org.json.JSONObject
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SetupTest {
	private val main = Profile("default", emptyList())
	private val work = Profile("work", listOf("CLAUDE_CONFIG_DIR=/home/me/.claude-work"))

	private val box = Host(JSONObject("""{"name": "box", "state": "connected", "accounts": [{"agent": "claude", "name": "default"}]}"""))

	private val setup = Setup(
		state = JSONObject(
			"""
			{
				"agents": {"gemini": [], "claude": ["/usr/bin/claude"], "browser": ["electron"], "shell": ["bash"]},
				"resume": {"codex": ["codex", "resume", "--last"]},
				"resume_id": {"claude": ["claude", "--resume", "{id}"]},
				"resume_env": {"claude": ["CLAUDE_CONFIG_DIR"]},
				"settings": {"usage": true, "profiles": {"claude": {"work": ["CLAUDE_CONFIG_DIR=~/.claude-work"]}}},
				"active_profile": {"claude": ["CLAUDE_CONFIG_DIR=/home/me/.claude-work"]}
			}
			""",
		),
		hosts = listOf(box),
		here = Here(
			home = "/home/me",
			accounts = listOf(
				Account(JSONObject("""{"agent": "claude", "name": "default", "plan": "Max"}""")),
				Account(JSONObject("""{"agent": "claude", "name": "work", "plan": "Team", "env": ["CLAUDE_CONFIG_DIR=/home/me/.claude-work"]}""")),
			),
		),
	)

	@Test
	fun `offers the agents that have a command, and resumes those that can go on`() {
		assertEquals(listOf("browser", "claude"), setup.agents)
		assertEquals(mapOf("codex" to listOf("codex", "resume", "--last"), "claude" to listOf("claude", "--resume")), setup.resume)
	}

	@Test
	fun `names a config pando saw an agent in by its directory, in full where that name is taken`() {
		val seen = """{"seen_env": {"claude": [["CLAUDE_CONFIG_DIR=/home/me/.claude-work"], ["CLAUDE_CONFIG_DIR=/srv/.claude-work"]]}}"""
		val profiles = Setup(JSONObject(seen), hosts = emptyList(), Here("/home/me")).profiles("claude", host = "")

		assertEquals(listOf("default", "work", ".claude-work"), profiles.map { it.name })
	}

	@Test
	fun `offers the profile a new session starts in first`() {
		assertEquals(listOf(work, main), setup.profiles("claude", host = ""))
		assertEquals(listOf(main), setup.profiles("claude", host = "box"))
		assertEquals(listOf(main), setup.profiles("codex", host = ""))
	}

	@Test
	fun `a profile spends its own sign-in, the default's where it picks no config`() {
		assertEquals("Team", setup.account("claude", work, host = "")?.plan)
		assertEquals("Max", setup.account("claude", Profile("loud", listOf("DEBUG=1")), host = "")?.plan)
		assertNull(setup.account("claude", Profile("new", listOf("CLAUDE_CONFIG_DIR=/home/me/.claude-new")), host = ""))
		assertNull(setup.account("codex", main, host = ""))
	}

	@Test
	fun `tells the profile a session runs in by what it was started with, else by its conversation`() {
		assertEquals(work, setup.profileOf(claude(env = work.env + "EDITOR=vi")))
		assertEquals(work, setup.profileOf(claude(talksIn = work.env)))
		assertNull(setup.profileOf(claude()))
	}

	@Test
	fun `moves a session to the other profiles of an agent that continues a conversation anywhere`() {
		assertEquals(listOf(main), setup.moves(claude(env = work.env)))
		assertEquals(listOf(work), setup.moves(claude()))
		assertEquals(emptyList(), setup.moves(claude().copy(talks = "gemini")))
		assertEquals(emptyList(), setup.moves(claude().copy(talks = ""))) // nothing was said in it yet
	}

	@Test
	fun `tells an agent from what else runs in a terminal`() {
		val terminal = claude().copy(agent = "shell")

		assertTrue(setup.harness(claude()))
		assertTrue(setup.harness(terminal.copy(program = "claude")))
		assertFalse(setup.harness(terminal.copy(program = "npm")))
		assertFalse(setup.harness(terminal.copy(agent = "browser", program = "electron")))
	}

	private fun claude(env: List<String> = emptyList(), talksIn: List<String> = emptyList()) = Session(
		id = "1",
		name = "fix",
		agent = "claude",
		workspace = Workspace("/home/me/shop", "/home/me/shop"),
		state = SessionState.IDLE,
		talks = "claude",
		talksIn = talksIn,
		env = env,
	)
}
