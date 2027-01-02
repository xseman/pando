package pando.data

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONArray
import org.json.JSONException
import org.json.JSONObject
import java.io.Closeable
import java.io.EOFException
import java.io.IOException
import java.io.InputStream
import java.net.ConnectException
import java.net.InetSocketAddress
import java.net.NetworkInterface
import java.net.NoRouteToHostException
import java.net.Socket
import java.net.SocketException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.util.concurrent.ConcurrentLinkedQueue
import java.util.zip.InflaterInputStream

/** The port a machine shares its daemon's socket on (docs/user/android.md). */
private const val PORT = 7337

/** How long an answer may take, in milliseconds, and how long when an agent has to come up for it (wakeWait in internal/daemon). */
const val PATIENCE = 10_000L
const val WAKING = 30_000L
const val FOREVER = Long.MAX_VALUE

/** What the daemon would not do, in its words. */
class Refused(message: String) : IOException(message)

/**
 * What changed at the daemon: one of [KINDS], and "connected" before them all. One older than v0.25, which tells its every event, has
 * also "screen" for what session [id] drew (proto.Event).
 */
data class Event(val kind: String, val id: String)

private val KINDS = listOf("sessions", "workspaces", "state", "hosts", "usage")

/** The pando daemon of [host], asked in a JSON object a line and answered in another (internal/proto). */
class Daemon(private val host: String) {
	/**
	 * Whether it answers more than one call on a connection, as one from v0.22 on does.
	 *
	 * ponytail: an older one is asked by [call] alone, and tells by "screen" events what it draws. Once none is left, drop both.
	 */
	var keeps = false
		private set

	/** Asks over a connection of its own, which closes as soon as nobody waits for the answer. */
	suspend fun call(method: String, params: JSONObject, patience: Long = PATIENCE): JSONObject = withContext(Dispatchers.IO) {
		Kept(connect()).use { heard(it.ask(method, params), patience) }
	}

	/** The [answer] to a call, when it comes in time and is no refusal. */
	suspend fun heard(answer: Deferred<JSONObject>, patience: Long): JSONObject {
		val told = withTimeoutOrNull(patience) { answer.await() } ?: throw SocketTimeoutException()

		keeps = told.optBoolean("kept") // each tells: another daemon may run there by now

		if (told.has("error")) {
			throw Refused(told.getString("error"))
		}

		return told
	}

	/** What changes from now on, until the connection breaks. A machine that fell asleep does not break it. */
	fun events(): Flow<Event> = callbackFlow {
		val connection = connect()

		launch {
			connection.ask("subscribe", json("kinds" to JSONArray(KINDS)))
			send(Event("connected", id = ""))

			while (true) {
				val event = connection.answer()

				send(Event(event.optString("event"), event.optString("id")))
			}
		}

		awaitClose { connection.close() } // the read waiting on it hears of nothing else
	}.flowOn(Dispatchers.IO)

	fun connect() = Connection(host)
}

/**
 * Calls over one connection, made anew when it broke: each takes one trip, as it has not to connect, and waits for none of those
 * before it. With a daemon that hangs up after an answer each has its own.
 */
class Line(private val daemon: Daemon) : Closeable {
	private val turn = Mutex()
	private var kept: Kept? = null

	suspend fun call(method: String, params: JSONObject = JSONObject(), patience: Long = PATIENCE): JSONObject {
		if (!daemon.keeps) {
			return daemon.call(method, params, patience)
		}

		val answer = turn.withLock {
			withContext(Dispatchers.IO) {
				val open = kept?.takeIf { it.open } ?: Kept(daemon.connect()).also { kept = it }

				open.ask(method, params)
			}
		}

		try {
			return daemon.heard(answer, patience)
		} catch (e: SocketTimeoutException) {
			close()
			throw e
		}
	}

	override fun close() {
		kept?.close()
	}
}

/** A [connection] with calls under way, whose answers come in their order. */
private class Kept(private val connection: Connection) : Closeable by connection {
	private val waiting = ConcurrentLinkedQueue<CompletableDeferred<JSONObject>>()

	val open get() = connection.open

	init {
		CoroutineScope(Dispatchers.IO).launch {
			try {
				while (true) {
					val answer = connection.answer()

					waiting.poll()?.complete(answer)
				}
			} catch (e: IOException) {
				close() // first, so that no call comes after those told here

				for (call in waiting) {
					call.completeExceptionally(e)
				}
			}
		}
	}

	fun ask(method: String, params: JSONObject): Deferred<JSONObject> {
		val answer = CompletableDeferred<JSONObject>()

		waiting += answer
		connection.ask(method, params)

		return answer
	}
}

/** A connection to the daemon of [host]: questions go out a line each, and the answers come back as lines. */
class Connection(host: String) : Closeable {
	private val socket = Socket()

	/** Packed into one zlib stream by a daemon that knows Request.Zlib: most screens are much like the one before. */
	private val answers by lazy {
		val input = socket.getInputStream().buffered()

		input.mark(1)
		val packed = input.read() == 0x78 // where zlib starts, and no JSON
		input.reset()

		(if (packed) Unpacked(input) else input).bufferedReader()
	}

	val open get() = !socket.isClosed

	init {
		socket.connect(InetSocketAddress(host, PORT), 5_000)
		socket.tcpNoDelay = true // a key does not wait until the one before it is acknowledged

		// Tailscale alone encrypts what goes there. With it off, whoever runs the Wi-Fi can answer to the machine's name.
		val way = NetworkInterface.getByInetAddress(socket.localAddress)?.name.orEmpty()

		if (way != "lo" && !way.startsWith("tun")) { // as Android names a VPN's
			socket.close()
			throw IOException("The way there is not through Tailscale. Is that on?")
		}
	}

	fun ask(method: String, params: JSONObject) {
		val request = json("method" to method, "params" to params, "keep" to true, "zlib" to true)

		socket.getOutputStream().write("$request\n".toByteArray())
	}

	/** The next answer, waited for. The daemon hung up when there is none or half of one. */
	fun answer(): JSONObject {
		try {
			return JSONObject(answers.readLine().orEmpty())
		} catch (_: JSONException) {
			throw EOFException()
		}
	}

	override fun close() = socket.close()
}

/** What [input] packs. InflaterInputStream claims to have more at any time, and a reader with a line in hand would wait for it. */
private class Unpacked(input: InputStream) : InflaterInputStream(input) {
	override fun available() = 0
}

/** What [read] makes of an answer, one of a shape the app does not know being a failure of the connection. */
fun <T> reading(read: () -> T): T {
	try {
		return read()
	} catch (e: Exception) { // a field is missing, a date is none
		throw IOException("It answers in a way this app does not know.", e)
	}
}

/** What to look at when a machine cannot be reached. */
fun IOException.reason(): String = when (this) {
	is UnknownHostException -> "No machine of that name. Is Tailscale on?"
	is NoRouteToHostException, is SocketTimeoutException -> "It does not answer. Is it awake, and Tailscale on?"
	is ConnectException -> "It is there, but shares no pando on port $PORT."
	is SocketException, is EOFException -> "It hung up. Is pando running there, and this phone let in?"
	else -> message ?: "The connection broke."
}

fun json(vararg fields: Pair<String, Any?>) = JSONObject(fields.toMap())

fun JSONArray?.strings(): List<String> = List(this?.length() ?: 0) { this!!.getString(it) }

fun JSONArray?.objects(): List<JSONObject> = List(this?.length() ?: 0) { this!!.getJSONObject(it) }

fun JSONArray?.arrays(): List<JSONArray> = List(this?.length() ?: 0) { this!!.getJSONArray(it) }
