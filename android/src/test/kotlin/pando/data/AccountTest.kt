package pando.data

import org.json.JSONObject
import kotlin.test.Test
import kotlin.test.assertEquals

class AccountTest {
	@Test
	fun `has a limit for each window, the plan's own before those of a model, else the fullest`() {
		val account = Account(
			JSONObject(
				"""
				{"agent": "claude", "limits": [
					{"window": "5h", "percent": 40},
					{"window": "7d", "percent": 96, "model": "Fable"},
					{"window": "7d", "percent": 30},
					{"window": "30d", "percent": 5, "pool": "chat"},
					{"window": "30d", "percent": 50, "pool": "code"}
				]}
				""",
			),
		)

		assertEquals(listOf(40f, 30f, 50f), account.windows.map { it.percent })
		assertEquals(listOf("Fable 7d"), account.beside(account.windows[1]).map { it.label })
	}

	@Test
	fun `says how long until a limit is whole again`() {
		val limit = Limit(JSONObject("""{"window": "7d", "percent": 1, "resets": "2027-01-03T10:00:00Z"}"""))
		val minute = 60_000L

		assertEquals("2d 3h", limit.left(limit.resets - (51 * 60 + 5) * minute))
		assertEquals("2h 20m", limit.left(limit.resets - 140 * minute))
		assertEquals("0m", limit.left(limit.resets + minute))
		assertEquals("", Limit(JSONObject("""{"window": "7d", "percent": 1}""")).left(0))
	}
}
