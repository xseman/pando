package pando.data

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.channelFlow
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.io.IOException

/**
 * The machines that let this phone in, each as soon as its pando answers: of those [known], and of those the machine of [repository]
 * knows, since the Tailscale of a phone tells other apps of none.
 */
fun findMachines(known: Set<String>, repository: MachineRepository): Flow<String> = channelFlow {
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
		ask(repository.neighbors())
	} catch (_: IOException) { // it is out of reach, and those known are all there are
	}
}
