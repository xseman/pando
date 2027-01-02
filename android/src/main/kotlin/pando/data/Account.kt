package pando.data

import org.json.JSONObject

/** A sign-in of an [agent] in the config [env] picks, with what its plan leaves of each window of time. */
class Account(json: JSONObject) {
	val agent: String = json.getString("agent")
	val env = json.optJSONArray("env").strings()
	val plan: String = json.optString("plan")

	/** Why the limits are not as they are now, empty when they are. */
	val note: String = json.optString("note")

	private val limits = json.optJSONArray("limits").objects().map { Limit(it) }

	/** A limit for each window: the plan's own, else the fullest (windowLimit in internal/ui). */
	val windows: List<Limit> = limits.groupBy { it.window }.values.map { all ->
		all.find { it.model.isEmpty() && it.pool.isEmpty() } ?: all.maxBy { it.percent }
	}

	/** The others of [limit]'s window: those of a single model, or of a pool apart. */
	fun beside(limit: Limit): List<Limit> = limits.filter { it.window == limit.window && it !== limit }
}

/** How much of an allowance is used, in [percent]. */
class Limit(json: JSONObject) {
	val window: String = json.getString("window")
	val pool: String = json.optString("pool")
	val model: String = json.optString("model")
	val percent = json.getDouble("percent").toFloat()
	val resets = timeOf(json.optString("resets"))

	val label = "$model $window".trim()

	/** How long until it is whole again at the time [now], empty where the service does not say. */
	fun left(now: Long): String {
		if (resets == 0L) {
			return ""
		}

		val minutes = maxOf(resets - now, 0) / 60_000
		val hours = minutes / 60

		return when {
			hours >= 24 -> "${hours / 24}d ${hours % 24}h"
			hours > 0 -> "${hours}h ${minutes % 60}m"
			else -> "${minutes}m"
		}
	}
}
