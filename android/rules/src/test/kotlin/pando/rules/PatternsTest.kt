package pando.rules

import com.pinterest.ktlint.rule.engine.api.Code
import com.pinterest.ktlint.rule.engine.api.KtLintRuleEngine
import com.pinterest.ktlint.rule.engine.core.api.AutocorrectDecision.ALLOW_AUTOCORRECT
import com.pinterest.ktlint.ruleset.standard.StandardRuleSetProvider
import kotlin.io.path.Path
import kotlin.io.path.absolute
import kotlin.test.Test
import kotlin.test.assertEquals

/** Runs the rules as the app has them: with ktlint's own, and by the .editorconfig of the repository. */
class PatternsTest {
	private val engine = KtLintRuleEngine(StandardRuleSetProvider().getRuleProviders() + Patterns().getRuleProviders())

	@Test
	fun `sets what has several lines and what leaves apart, and puts a body in braces`() {
		val code = """
			fun greet(names: List<String>, last: Int): String {
				val first = names.first()
				if (first.isEmpty()) return "nobody"
				var said = ""
				for (name in names) said += name
				while (said.length > last) {
					said = said.dropLast(1)
					// cut
					if (said.isEmpty()) {
						println("all of it")
						break
					}
					println(said)
				}
				val end = when (last) {
					0 -> "."
					1 -> {
						println("one")
						"!"
					}
					else -> "?"
				}
				if (end == "?") println(said) else if (end == ".") println(end) else println(last)
				names.map { name ->
					println(name)
					name.length
				}
				return said + end
			}
		"""

		val formatted = """
			fun greet(names: List<String>, last: Int): String {
				val first = names.first()
				if (first.isEmpty()) {
					return "nobody"
				}

				var said = ""
				for (name in names) {
					said += name
				}

				while (said.length > last) {
					said = said.dropLast(1)

					// cut
					if (said.isEmpty()) {
						println("all of it")

						break
					}

					println(said)
				}

				val end = when (last) {
					0 -> "."

					1 -> {
						println("one")
						"!"
					}

					else -> "?"
				}

				if (end == "?") {
					println(said)
				} else if (end == ".") {
					println(end)
				} else {
					println(last)
				}

				names.map { name ->
					println(name)
					name.length
				}

				return said + end
			}
		"""

		assertEquals(formatted.trimIndent() + "\n", engine.format(sample(code)) { ALLOW_AUTOCORRECT })
	}

	@Test
	fun `says what only the author can put right`() {
		val code = """
			fun mark(a: Int, b: Int, c: Int, d: Int): String {
				if (a == 0) {
					return "none"
				} else {
					println(b)
				}

				listOf(c, d).forEach { println(it) }

				return if (a == 1) {
					"one"
				} else if (a == 2) {
					"two"
				} else {
					"many"
				}
			}
		"""

		assertEquals(listOf("max-parameters", "no-else-after-jump", "no-for-each", "no-nested-if"), complaints(code))
	}

	@Test
	fun `leaves a declaration at the block that uses it, and an if for its value on its line`() {
		val code = """
			@Composable
			fun Mark(a: Int, b: Int, c: Int, d: Int) {
				println(a + b + c + d)

				val text = if (a == 1) "one" else "many"
				if (text == "one") {
					return
				}

				val lengths = listOf(text).map { if (it == "many") 0 else it.length }
				val (first) = lengths
				val second = 2

				if (first == second) {
					throw IllegalStateException()
				}
			}
		"""

		assertEquals(emptyList(), complaints(code))
	}

	private fun sample(code: String) = Code.fromSnippetWithPath(code.trimIndent() + "\n", Path("Sample.kt").absolute())

	private fun complaints(code: String): List<String> = buildList {
		engine.lint(sample(code)) { add(it.ruleId.value.substringAfter(':')) }
	}
}
