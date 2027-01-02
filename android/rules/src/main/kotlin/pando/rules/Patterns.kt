package pando.rules

import com.pinterest.ktlint.cli.ruleset.core.api.RuleSetProviderV3
import com.pinterest.ktlint.rule.engine.core.api.AutocorrectDecision
import com.pinterest.ktlint.rule.engine.core.api.AutocorrectDecision.ALLOW_AUTOCORRECT
import com.pinterest.ktlint.rule.engine.core.api.ElementType
import com.pinterest.ktlint.rule.engine.core.api.Rule
import com.pinterest.ktlint.rule.engine.core.api.RuleAutocorrectApproveHandler
import com.pinterest.ktlint.rule.engine.core.api.RuleId
import com.pinterest.ktlint.rule.engine.core.api.RuleProvider
import com.pinterest.ktlint.rule.engine.core.api.RuleSetId
import com.pinterest.ktlint.rule.engine.core.api.children20
import com.pinterest.ktlint.rule.engine.core.api.hasModifier
import com.pinterest.ktlint.rule.engine.core.api.indent20
import com.pinterest.ktlint.rule.engine.core.api.isCode
import com.pinterest.ktlint.rule.engine.core.api.isWhiteSpaceWithNewline20
import com.pinterest.ktlint.rule.engine.core.api.nextSibling20
import com.pinterest.ktlint.rule.engine.core.api.parent
import com.pinterest.ktlint.rule.engine.core.api.recursiveChildren20
import com.pinterest.ktlint.rule.engine.core.api.replaceTextWith
import com.pinterest.ktlint.rule.engine.core.api.upsertWhitespaceBeforeMe
import org.jetbrains.kotlin.com.intellij.lang.ASTNode

/** The patterns of this repository ktlint has no rule for, most of them as .golangci.yml has them for the Go. */
class Patterns : RuleSetProviderV3(RuleSetId("pando")) {
	override fun getRuleProviders(): Set<RuleProvider> = setOf(
		RuleProvider { Paragraphs() },
		RuleProvider { Braces() },
		RuleProvider { NoElseAfterJump() },
		RuleProvider { NoNestedIf() },
		RuleProvider { NoForEach() },
		RuleProvider { MaxParameters() },
	)
}

/** Says what is wrong at a node, and how a program puts that right, null when only the author can. */
private typealias Report = (at: ASTNode, message: String, fix: (() -> Unit)?) -> Unit

/** A rule that looks at each node of a file for itself, ktlint_pando_[name] in .editorconfig. */
abstract class Pattern(name: String) :
	Rule(RuleId("pando:$name"), About()),
	RuleAutocorrectApproveHandler {
	internal abstract fun check(node: ASTNode, report: Report)

	override fun beforeVisitChildNodes(
		node: ASTNode,
		emit: (offset: Int, errorMessage: String, canBeAutoCorrected: Boolean) -> AutocorrectDecision,
	) {
		check(node) { at, message, fix ->
			if (emit(at.startOffset, message, fix != null) == ALLOW_AUTOCORRECT) {
				fix?.invoke()
			}
		}
	}
}

/** What is in a node besides its brackets and comments: the statements of a block, the parameters of a list. */
private val ASTNode.steps get() = children20.filter { it.isCode && it.firstChildNode != null }.toList()

/** The if this one is a branch of, itself when it is none. */
private val ASTNode.chain: ASTNode get() = when (parent?.elementType) {
	ElementType.THEN, ElementType.ELSE -> parent?.parent?.chain ?: this
	else -> this
}

/**
 * Code reads in paragraphs: a blank line goes around a statement of several lines, and before one that leaves its block. Right above
 * it may be a single declaration that it uses.
 */
class Paragraphs : Pattern("paragraphs") {
	override fun check(node: ASTNode, report: Report) {
		val steps = when (node.elementType) {
			ElementType.BLOCK -> node.steps
			ElementType.WHEN -> node.steps.filter { it.elementType == ElementType.WHEN_ENTRY }
			else -> return
		}

		for ((i, step) in steps.withIndex().drop(1)) {
			val last = steps[i - 1]
			val breaks = last.breaksTo(step)
			val glued = last.isDeclarationFor(step) && (i == 1 || steps[i - 2].breaksTo(last).any { it.isBlank() })
			val apart = step.elementType in LEAVING || last.isLong() || (step.isLong() && !glued)

			if (apart && breaks.isNotEmpty() && breaks.none { it.isBlank() }) {
				report(step, "A blank line goes before this") {
					breaks.first().replaceTextWith("\n" + breaks.first().text)
				}
			}
		}
	}

	/** The line breaks between this and the [next] step, more than one when a comment is there. */
	private fun ASTNode.breaksTo(next: ASTNode): List<ASTNode> {
		val between = generateSequence(nextSibling20) { it.nextSibling20 }.takeWhile { it != next }

		return between.filter { it.isWhiteSpaceWithNewline20 }.toList()
	}

	private fun ASTNode.isBlank() = text.count { it == '\n' } > 1

	private fun ASTNode.isLong() = textContains('\n') && elementType !in DECLARATIONS

	private fun ASTNode.isDeclarationFor(next: ASTNode): Boolean {
		val declared = if (elementType == ElementType.DESTRUCTURING_DECLARATION) steps else listOf(this)
		val names = declared.mapNotNull { it.findChildByType(ElementType.IDENTIFIER)?.text }

		return elementType in DECLARATIONS && !textContains('\n') && next.recursiveChildren20.any { it.elementType == ElementType.IDENTIFIER && it.text in names }
	}

	private companion object {
		val DECLARATIONS = setOf(ElementType.PROPERTY, ElementType.DESTRUCTURING_DECLARATION)
		val LEAVING = setOf(ElementType.RETURN, ElementType.BREAK, ElementType.CONTINUE)
	}
}

/** A body is in braces, a guard's too: without them a second statement changes the flow unseen. */
class Braces : Pattern("braces") {
	override fun check(node: ASTNode, report: Report) {
		val bodies = listOf(ElementType.THEN, ElementType.ELSE, ElementType.BODY).mapNotNull { node.findChildByType(it) }

		if (node.chain.mayBeValue()) {
			return
		}

		for (body in bodies.filter { it.isBare() }) {
			report(body, "A body is in braces, on lines of its own") {
				body.upsertWhitespaceBeforeMe(node.indent20 + "\t") // over several lines it gets them from ktlint's own rules
			}
		}
	}

	/** Whether it is an if for its value, as far as the text tells: the last statement of a lambda may be what that returns. */
	private fun ASTNode.mayBeValue(): Boolean {
		val block = parent?.takeIf { it.elementType == ElementType.BLOCK }
		val returns = block?.parent?.elementType != ElementType.FUN && block?.parent?.elementType != ElementType.BODY

		return findChildByType(ElementType.ELSE) != null && (block == null || (returns && block.steps.last() == this))
	}

	private fun ASTNode.isBare(): Boolean {
		val chained = elementType == ElementType.ELSE && firstChildNode?.elementType == ElementType.IF

		return firstChildNode?.elementType != ElementType.BLOCK && !chained
	}
}

/** What leaves needs no else: the main path stays at the left edge. */
class NoElseAfterJump : Pattern("no-else-after-jump") {
	override fun check(node: ASTNode, report: Report) {
		val other = node.findChildByType(ElementType.ELSE) ?: return
		val last = node.findChildByType(ElementType.THEN)?.findChildByType(ElementType.BLOCK)?.steps?.lastOrNull()

		if (node.parent?.elementType == ElementType.BLOCK && last?.elementType in JUMPS) {
			report(other, "What is before this leaves, so it needs no else", null)
		}
	}

	private companion object {
		val JUMPS = setOf(ElementType.RETURN, ElementType.THROW, ElementType.BREAK, ElementType.CONTINUE)
	}
}

/** An if for its value has one condition: with a second one it is a when. */
class NoNestedIf : Pattern("no-nested-if") {
	override fun check(node: ASTNode, report: Report) {
		if (node.elementType == ElementType.IF && node != node.chain && node.chain.parent?.elementType != ElementType.BLOCK) {
			report(node, "With a second condition it is a when", null)
		}
	}
}

/** A for reads the same everywhere, and can be left. */
class NoForEach : Pattern("no-for-each") {
	override fun check(node: ASTNode, report: Report) {
		if (node.elementType == ElementType.CALL_EXPRESSION && node.firstChildNode.text in setOf("forEach", "forEachIndexed")) {
			report(node, "This is a for", null)
		}
	}
}

/** More than three parameters are a class. A composable has one for each thing it shows, an override those it is given. */
class MaxParameters : Pattern("max-parameters") {
	override fun check(node: ASTNode, report: Report) {
		val parameters = node.findChildByType(ElementType.VALUE_PARAMETER_LIST)?.steps.orEmpty()
		val composable = node.findChildByType(ElementType.MODIFIER_LIST)?.steps.orEmpty().any { it.text == "@Composable" }

		if (node.elementType == ElementType.FUN && parameters.size > 3 && !composable && !node.hasModifier(ElementType.OVERRIDE_KEYWORD)) {
			report(node, "More than three parameters are a class", null)
		}
	}
}
