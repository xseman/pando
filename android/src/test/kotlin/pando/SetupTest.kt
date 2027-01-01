package pando

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class SetupTest {
	private val main = Profile("default", emptyList())
	private val work = Profile("work", listOf("CLAUDE_CONFIG_DIR=/home/me/.claude-work"))

	private val setup = Setup(
		variables = mapOf("claude" to listOf("CLAUDE_CONFIG_DIR")),
		profiles = mapOf("claude" to listOf(main, work)),
	)

	@Test
	fun `tells the profile a session runs in by what it was started with, else by its conversation`() {
		assertEquals(work, setup.profileOf(claude(env = work.env + "EDITOR=vi")))
		assertEquals(work, setup.profileOf(claude(talksIn = work.env)))
		assertNull(setup.profileOf(claude()))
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
