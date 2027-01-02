package pando.screens.sessions

import androidx.compose.runtime.Immutable
import pando.data.Machine
import pando.data.Session
import pando.data.SessionState
import pando.data.Workspace
import pando.data.hostOf
import java.text.Normalizer

/** A row of the list. */
@Immutable
sealed interface TreeItem {
	/** Tells it from the others, whatever it says. */
	val key: String

	/** A project over what it has: on all machines with it, the first of [paths] leading the others, or the [part] of it on one host. */
	data class Project(
		val paths: List<String>,
		val part: Boolean,
		/** The host to name: the one it is on alone, or the part's. */
		val host: String,
		/** The branch of its own checkout, empty for the usual ones. */
		val branch: String,
		val sessions: List<Session>,
		val folded: Boolean,
		val pinned: Boolean,
		/** Whether it is among those on top, in the user's order, not among the rest. */
		val top: Boolean,
	) : TreeItem {
		val path get() = paths.first()
		val name get() = path.substringAfterLast('/').ifEmpty { "other" }
		val dozes get() = sessions.all { it.state == SessionState.ASLEEP }
		override val key get() = when {
			part -> "machine:$path"
			top -> path
			else -> "open:$path" // opened there, it is not folded once it comes on top
		}
	}

	data class Worktree(val workspace: Workspace) : TreeItem {
		override val key get() = "worktree:${workspace.path}"
	}

	data class Leaf(val session: Session) : TreeItem {
		override val key get() = "session:${session.id}"
	}

	/** What the agent of a session started. */
	data class Started(override val key: String, val text: String) : TreeItem

	/** So many more [things], shown by a tap: the worktrees of a project without a session, or the projects. */
	data class More(override val key: String, val count: Int, val things: String) : TreeItem
}

/**
 * A row with where it hangs: [depth] levels in, -1 for a heading. Of the lines that lead to the rows, [on] has a bit for each level
 * whose line goes on below this one. One that stands [apart] starts what has nothing to do with the rows before it.
 */
data class TreeNode(
	val item: TreeItem,
	val depth: Int,
	val on: Int,
	val apart: Boolean = false,
)

/**
 * Lays what a [machine] has out as Sessions of the TUI does (treeRows in internal/ui): a project over the sessions in its own checkout
 * and its worktrees over theirs. Those with a session awake and the pinned ones are on top as the user ordered them, the rest A to Z
 * behind a row that counts them. A project is open or folded as it is there, unless the phone [toggled] it. A [search] leaves the rows
 * it finds, whatever they are folded in.
 */
fun treeOf(machine: Machine, toggled: Set<String>, search: String): List<TreeNode> {
	val rows = Tree(machine, toggled, unfolded = search.isNotEmpty()).lay()

	return lined(found(rows, search))
}

private class Tree(machine: Machine, private val toggled: Set<String>, private val unfolded: Boolean) {
	private val setup = machine.setup
	private val sessions = machine.sessions.sortedWith(compareBy({ it.created }, { it.id })) // none moves by itself
	private val byWorktree = sessions.groupBy { it.workspace.path }

	/** As their workspace is by now, or one is in two places. */
	private val byProject = sessions.groupBy { session ->
		machine.workspaces.find { it.path == session.workspace.path }?.project.orEmpty()
	}

	private val worktrees = machine.workspaces.groupBy { it.project }
	private val origins = machine.workspaces.associate { it.project to it.origin }
	private val homes = setup.hosts.associate { it.name to it.home } + ("" to setup.home)
	private val rows = mutableListOf<Pair<TreeItem, Int>>()

	/** The rows, each with its depth. */
	fun lay(): List<Pair<TreeItem, Int>> {
		val hosts = worktrees.keys.filter { hostOf(it).isNotEmpty() }
		val outside = byProject.keys.filter { it.isEmpty() } // of sessions in no known worktree
		val projects = (setup.projects + hosts + outside).distinct()

		val leads = leadsOf(projects)
		val (top, rest) = projects.groupBy { leads[it] ?: it }.values.partition(::onTop)

		for (machines in top) {
			project(machines, top = true)
		}

		if (rest.isNotEmpty() && !unfolded) {
			rows += TreeItem.More("more:", rest.size, "project") to -1
		}

		if (unfolded || "more:" in toggled) {
			for (machines in rest.sortedBy { it.first().substringAfterLast('/').lowercase() }) {
				project(machines, top = false)
			}
		}

		return rows
	}

	private fun onTop(machines: List<String>): Boolean =
		machines.any { project -> project in setup.pinned || byProject[project].orEmpty().any { it.state != SessionState.ASLEEP } }

	/** Adds a project as it is on all of its [machines], the one that leads them first. */
	private fun project(machines: List<String>, top: Boolean) {
		val lead = machines.first()
		val (own, parts) = machines.partition { machines.size == 1 || hostOf(it).isEmpty() } // without and with a row under the heading
		val all = machines.flatMap { byProject[it].orEmpty() }
		val bare = lead.isNotEmpty() && all.isEmpty() && !top && machines.size == 1

		val heading = TreeItem.Project(
			paths = machines,
			part = false,
			host = if (machines.size == 1) hostOf(lead) else "",
			branch = if (own.isEmpty()) "" else branchOf(lead),
			sessions = all,
			folded = !unfolded && (bare || if (top) (lead in setup.folded) != (lead in toggled) else "open:$lead" !in toggled),
			pinned = machines.any { it in setup.pinned },
			top = top,
		)

		rows += heading to -1

		if (heading.folded) {
			return
		}

		for (path in own) {
			inside(path)
		}

		for (path in parts) {
			val key = "machine:$path"

			val part = TreeItem.Project(
				paths = listOf(path),
				part = true,
				host = hostOf(path),
				branch = branchOf(path),
				sessions = byProject[path].orEmpty(),
				folded = !unfolded && (key in setup.folded) != (key in toggled),
				pinned = false,
				top = top,
			)

			rows += part to -1

			if (!part.folded) {
				inside(path)
			}
		}
	}

	private fun branchOf(project: String): String {
		val branch = worktrees[project].orEmpty().find { it.main }?.branch.orEmpty()

		return if (branch == "main" || branch == "master") "" else branch
	}

	/** Adds what [project] has: the sessions in its own checkout, the worktrees in use, and those that are not. */
	private fun inside(project: String) {
		val linked = worktrees[project].orEmpty().filter { !it.main }
		val (used, empty) = linked.partition { unfolded || it.path in byWorktree }

		for (session in byProject[project].orEmpty()) {
			if (linked.none { it.path == session.workspace.path }) {
				leaf(session, depth = 0)
			}
		}

		nested(used)

		if (empty.isNotEmpty()) {
			val more = TreeItem.More("more:$project", empty.size, "worktree")

			rows += more to 0

			if (more.key in toggled) {
				nested(empty)
			}
		}
	}

	/** Adds [worktrees] over their sessions, one made from another of them under that. */
	private fun nested(worktrees: List<Workspace>) {
		val paths = worktrees.map { it.path }
		val left = worktrees.toMutableSet()

		fun add(worktree: Workspace, depth: Int) {
			if (!left.remove(worktree)) {
				return
			}

			rows += TreeItem.Worktree(worktree) to depth

			for (session in byWorktree[worktree.path].orEmpty()) {
				leaf(session, depth + 1)
			}

			for (child in worktrees.filter { it.parent == worktree.path }) {
				add(child, depth + 1)
			}
		}

		for (worktree in worktrees.filter { it.parent !in paths } + worktrees) { // all of them last, as two could name each other
			add(worktree, depth = 0)
		}
	}

	private fun leaf(session: Session, depth: Int) {
		rows += TreeItem.Leaf(session) to depth

		for ((i, text) in session.started.withIndex()) {
			rows += TreeItem.Started("${session.id}:$i", text) to depth + 1
		}
	}

	/** Each of [projects] that is on several machines, to the first of them: by the repository it comes from, or by its place under home (leadsOf in internal/ui). */
	private fun leadsOf(projects: List<String>): Map<String, String> {
		val leads = mutableMapOf<String, String>()
		val taken = mutableSetOf<Pair<String, String>>() // a second clone on a machine is a project of its own

		for ((i, project) in projects.withIndex()) {
			val host = hostOf(project)
			val origin = origins[project].orEmpty()

			val like = projects.take(i).filter { other ->
				val theirs = origins[other].orEmpty()

				hostOf(other) != host &&
					(origin == theirs || origin.isEmpty() || theirs.isEmpty()) &&
					leads.getOrDefault(other, other) == other &&
					(other to host) !in taken
			}

			val lead = like.find { placeOf(it) == placeOf(project) } ?: like.find { origin.isNotEmpty() && origins[it] == origin }

			if (host.isNotEmpty() && lead != null) {
				leads[project] = lead
				leads[lead] = lead
				taken += lead to host
			}
		}

		return leads
	}

	/** Where [project] is on its machine, with ~ for the home directory there. */
	private fun placeOf(project: String): String {
		val host = hostOf(project)
		val home = homes[host].orEmpty()
		val path = project.removePrefix("$host:")

		return if (home.isNotEmpty() && path.startsWith("$home/")) "~" + path.removePrefix(home) else path
	}
}

/**
 * Those of [rows] with every word of [search] in them or in what they hang under, whatever their case, accents and separators, and what
 * those hang under (matching in internal/ui).
 */
private fun found(rows: List<Pair<TreeItem, Int>>, search: String): List<Pair<TreeItem, Int>> {
	val words = loose(search).split(' ')
	var texts = emptyList<String>() // of the row at hand and of those it hangs under, by their levels

	val hits = rows.map { row ->
		texts = List(levelOf(row)) { texts.getOrElse(it) { "" } } + loose(textOf(row.first))

		val text = texts.joinToString(" ")

		words.all { it in text }
	}

	var below = 0 // the level of the row kept last

	val kept = rows.indices.reversed().filter { i ->
		val level = levelOf(rows[i])
		val keeps = hits[i] || level < below

		if (keeps) {
			below = level
		}

		keeps
	}

	return kept.asReversed().map { rows[it] }
}

/** How deep a row hangs, where what a project has on a host hangs under the project too. */
private fun levelOf(row: Pair<TreeItem, Int>): Int {
	val (item, depth) = row

	if (item is TreeItem.Project) {
		return if (item.part) 1 else 0
	}

	return depth + 2
}

/** What [item] is found by: what its row says, and the folder a project is in. */
private fun textOf(item: TreeItem): String = when (item) {
	is TreeItem.Project -> item.path.split('/').takeLast(2).joinToString(" ") + " " + item.branch
	is TreeItem.Worktree -> item.workspace.name
	is TreeItem.Leaf -> item.session.name
	is TreeItem.Started -> item.text
	is TreeItem.More -> ""
}

/** [text] without its case and accents and without what parts the words of a name (loose in internal/ui). */
private fun loose(text: String): String =
	Normalizer.normalize(text.lowercase(), Normalizer.Form.NFD).filter { it !in "/_-." && it.category != CharCategory.NON_SPACING_MARK }

/** [rows], each with its depth, and the lines of the tree they are on (treeLines in internal/ui). */
private fun lined(rows: List<Pair<TreeItem, Int>>): List<TreeNode> {
	var on = 0 // a bit for each level a row further down hangs on

	val nodes = rows.indices.reversed().map { i ->
		val (item, depth) = rows[i]

		if (depth < 0) {
			val part = item is TreeItem.Project && item.part
			val heading = TreeNode(item, depth, on and 1, apart = !part && i > 0 && rows[i - 1].second >= 0)
			on = if (part) 1 else 0 // the line above leads on to it

			return@map heading
		}

		val below = on and (1 shl depth + 1) - 1
		on = below or (1 shl depth)

		TreeNode(item, depth, below)
	}

	return nodes.asReversed()
}
