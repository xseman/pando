package pando

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SetupTest {
	private val main = Profile("default", emptyList())
	private val work = Profile("work", listOf("CLAUDE_CONFIG_DIR=/home/me/.claude-work"))

	private val setup = Setup(
		agents = listOf("browser", "claude"),
		programs = setOf("claude"),
		moves = setOf("claude"),
		variables = mapOf("claude" to listOf("CLAUDE_CONFIG_DIR")),
		profiles = mapOf("claude" to listOf(main, work), "gemini" to listOf(main)),
		active = mapOf("claude" to work.env),
		hosts = listOf(Host("box", connected = true, home = "/home/it", profiles = mapOf("claude" to listOf(main)))),
	)

	@Test
	fun `offers the profile a new session starts in first`() {
		assertEquals(listOf(work, main), setup.profiles("claude", host = ""))
		assertEquals(listOf(main), setup.profiles("claude", host = "box"))
		assertEquals(listOf(main), setup.profiles("codex", host = ""))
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
		state = State.IDLE,
		talks = "claude",
		talksIn = talksIn,
		env = env,
	)
}
