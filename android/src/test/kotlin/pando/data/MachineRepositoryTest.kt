package pando.data

import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import java.net.InetAddress
import java.net.ServerSocket
import kotlin.concurrent.thread
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

/** A loopback address of its own: at the usual one a real daemon may be let in. */
private const val HOST = "127.0.0.2"

class MachineRepositoryTest {
	private val server = ServerSocket(7337, 50, InetAddress.getByName(HOST))
	private val asked = mutableListOf<String>()

	private val login = Workspace("/home/me/trees/login", "/home/me/shop", "login")
	private val repository = MachineRepository(HOST)

	@AfterTest
	fun close() = server.close()

	@Test
	fun `kills the sessions of a worktree when nothing else keeps it`() {
		serve { if ("session.kill" in asked) null else "kill the sessions in this workspace first" }

		runBlocking { repository.deleteWorktree(login, listOf("fix", "plan")) }

		assertEquals(listOf("workspace.remove", "session.kill", "session.kill", "workspace.remove"), asked)
	}

	@Test
	fun `keeps the sessions of a worktree that stays anyway`() {
		serve { "it has uncommitted files: commit or delete them first" }

		assertFailsWith<Refused> {
			runBlocking { repository.deleteWorktree(login, listOf("fix")) }
		}

		assertEquals(listOf("workspace.remove"), asked)
	}

	/** Answers as a daemon that removes nothing while it has a [refusal]. */
	private fun serve(refusal: () -> String?) {
		thread(isDaemon = true) {
			while (!server.isClosed) {
				server.accept().use { socket ->
					val method = JSONObject(socket.getInputStream().bufferedReader().readLine()).getString("method")
					val error = if (method == "workspace.remove") refusal() else null

					asked += method
					socket.getOutputStream().write("${json("error" to error)}\n".toByteArray())
				}
			}
		}
	}
}
