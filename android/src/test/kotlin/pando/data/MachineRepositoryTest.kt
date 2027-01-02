package pando.data

import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import java.io.IOException
import java.net.BindException
import java.net.InetAddress
import java.net.NetworkInterface
import java.net.ServerSocket
import java.net.SocketException
import kotlin.concurrent.thread
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

/** A loopback address of its own: at the usual one a real daemon may be let in. */
private const val HOST = "127.0.0.2"

class MachineRepositoryTest {
	private val server = ServerSocket(7337, 50, InetAddress.getByName(HOST))
	private var serving: Thread? = null
	private val asked = mutableListOf<String>()

	private val login = Workspace("/home/me/trees/login", "/home/me/shop", "login")
	private val repository = MachineRepository(HOST)

	/** The port is free for the next test only once nothing waits in accept. */
	@AfterTest
	fun close() {
		server.close()
		serving?.join()
	}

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

	@Test
	fun `says nothing to a machine it does not reach through a VPN`() {
		val ways = NetworkInterface.getNetworkInterfaces().asSequence().filter { it.isUp && !it.isLoopback && !it.name.startsWith("tun") }
		val stranger = ways.flatMap { it.inetAddresses.asSequence() }.firstNotNullOfOrNull(::listen) ?: return // the machine is offline

		stranger.use {
			assertFailsWith<IOException> {
				runBlocking { MachineRepository(it.inetAddress.hostAddress!!).sessionsIn(listOf(login.path)) }
			}

			assertEquals(-1, it.accept().getInputStream().read())
		}
	}

	/** Listens as a daemon does, unless one is let in there already. */
	private fun listen(address: InetAddress): ServerSocket? = try {
		ServerSocket(7337, 50, address)
	} catch (_: BindException) {
		null
	}

	/** Answers as a daemon that removes nothing while it has a [refusal]. */
	private fun serve(refusal: () -> String?) {
		serving = thread(isDaemon = true) {
			while (true) {
				val caller = try {
					server.accept()
				} catch (_: SocketException) { // the test is over
					break
				}

				caller.use { socket ->
					val method = JSONObject(socket.getInputStream().bufferedReader().readLine()).getString("method")
					val error = if (method == "workspace.remove") refusal() else null

					asked += method
					socket.getOutputStream().write("${json("error" to error)}\n".toByteArray())
				}
			}
		}
	}
}
