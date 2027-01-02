package pando.data

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.channelFlow
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.io.IOException

/**
 * The machines that let this phone in, each as soon as its pando answers: of those [known], and of those [remote] knows, since the
 * Tailscale of a phone tells other apps of none.
 */
fun findMachines(known: Set<String>, remote: Remote): Flow<String> = channelFlow {
	val asked = mutableSetOf<String>()

	fun ask(names: Collection<String>) {
		for (name in names.filter(asked::add)) {
			launch {
				try {
					Daemon(name).call("ping", JSONObject())
					send(name)
				} catch (_: IOException) { // it is off, has no pando or keeps the phone out
				}
			}
		}
	}

	ask(known)

	try {
		ask(neighborsOf(remote))
	} catch (_: IOException) { // it is out of reach, and those known are all there are
	}
}

/** The other machines [remote] knows: its hosts, and those its Tailscale has (host.find). */
private suspend fun neighborsOf(remote: Remote): List<String> {
	val answer = remote.daemon.call("host.find", json("names" to true))

	val found = reading {
		answer.optJSONArray("result").objects().filter { "Tailscale" in it.getString("from") && !it.optBoolean("offline") }
	}

	return remote.machine?.setup?.hosts.orEmpty().map { it.name.substringAfter('@') } + found.map { it.getString("name") }
}
