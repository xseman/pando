package pando

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class TreeTest {
	private val shop = checkout("/home/me/shop")
	private val login = worktree(shop, "login")
	private val docs = checkout("/home/me/docs")

	@Test
	fun `hangs the sessions of a checkout on the project, those of its worktrees under these`() {
		val rows = draw(
			sessions = listOf(session("fix", login), session("plan", shop), session("old", login, State.ASLEEP)),
			workspaces = listOf(shop, login),
		)

		assertEquals(
			"""
			shop
			├ plan
			└ ⎇ login
			  ├ fix
			  └ old
			""".trimIndent(),
			rows,
		)
	}

	@Test
	fun `puts a worktree made from another one under it, the ones nobody works in behind a count`() {
		val mobile = worktree(shop, "mobile", parent = login)
		val spare = worktree(shop, "spare")
		val sessions = listOf(session("phone", mobile), session("fix", login), session("plan", shop))
		val workspaces = listOf(shop, mobile, login, spare)

		assertEquals(
			"""
			shop
			├ plan
			├ ⎇ login
			│ ├ fix
			│ └ ⎇ mobile
			│   └ phone
			└ 1 more worktree
			""".trimIndent(),
			draw(sessions, workspaces),
		)

		assertEquals(
			"""
			shop
			├ plan
			├ ⎇ login
			│ ├ fix
			│ └ ⎇ mobile
			│   └ phone
			├ 1 more worktree
			└ ⎇ spare
			""".trimIndent(),
			draw(sessions, workspaces, toggled = setOf("more:/home/me/shop")),
		)
	}

	@Test
	fun `shows each worktree once when two name each other`() {
		val a = worktree(shop, "a").copy(parent = "/home/me/trees/b")
		val b = worktree(shop, "b").copy(parent = "/home/me/trees/a")

		val rows = draw(listOf(session("one", a), session("two", b)), listOf(shop, a, b))

		assertEquals(
			"""
			shop
			└ ⎇ a
			  ├ one
			  └ ⎇ b
			    └ two
			""".trimIndent(),
			rows,
		)
	}

	@Test
	fun `keeps the projects at work and the pinned ones on top, in the user's order`() {
		val blog = checkout("/home/me/Blog")
		val sessions = listOf(session("nap", shop, State.ASLEEP), session("write", docs), session("later", blog, State.FLAG))
		val workspaces = listOf(shop, docs, blog, checkout("/home/me/attic"), checkout("/home/me/notes"))

		val setup = Setup(
			projects = listOf("/home/me/shop", "/home/me/notes", "/home/me/docs", "/home/me/Blog", "/home/me/attic"),
			pinned = listOf("/home/me/notes"),
		)

		assertEquals(
			"""
			notes
			docs
			└ write
			Blog
			└ later
			2 more projects
			""".trimIndent(),
			draw(sessions, workspaces, setup),
		)

		assertEquals(
			"""
			notes
			docs
			└ write
			Blog
			└ later
			2 more projects
			attic
			shop ▸ 1
			""".trimIndent(),
			draw(sessions, workspaces, setup, toggled = setOf("more:")),
		)
	}

	@Test
	fun `folds what is folded there, unless the phone has it the other way`() {
		val sessions = listOf(session("plan", shop), session("write", docs))
		val setup = Setup(projects = listOf("/home/me/shop", "/home/me/docs"), folded = listOf("/home/me/shop"))

		assertEquals("shop ▸ 1\ndocs\n└ write", draw(sessions, listOf(shop, docs), setup))
		assertEquals("shop\n└ plan\ndocs ▸ 1", draw(sessions, listOf(shop, docs), setup, toggled = setOf("/home/me/shop", "/home/me/docs")))
	}

	@Test
	fun `keeps a project that was opened behind the count open once it is on top`() {
		val opened = setOf("more:", "open:/home/me/docs")

		assertEquals("1 more project\ndocs\n└ write", draw(listOf(session("write", docs, State.ASLEEP)), listOf(docs), toggled = opened))
		assertEquals("docs\n└ write", draw(listOf(session("write", docs)), listOf(docs), toggled = opened))
	}

	@Test
	fun `has a session in one place, whatever its worktree was and became`() {
		val fix = session("fix", Workspace(login.path, project = ""))

		assertEquals("shop\n└ ⎇ login\n  └ fix", draw(listOf(fix), listOf(shop, login)))
		assertEquals("shop\n└ ⎇ login\n  └ fix\n1 more project", draw(listOf(fix), listOf(shop, login, checkout(login.path))))
	}

	@Test
	fun `ranks an exit somebody saw under a quiet session, one nobody saw and a flag with what is done`() {
		val exit = session("build", shop, State.EXITED)
		val done = session("fix", shop, State.DONE)

		assertTrue(exit.rank > session("plan", shop).rank)
		assertEquals(done.rank, exit.copy(unseen = true).rank)
		assertEquals(done.rank, session("later", shop, State.FLAG).rank)
	}

	@Test
	fun `lists a project of several machines once, over what each has`() {
		val there = Workspace("box:/home/it/shop", "box:/home/it/shop", "main", main = true)
		val loadTest = Workspace("box:/home/it/trees/load", there.project, "load")
		val bench = Workspace("box:/home/it/bench", "box:/home/it/bench", "gpu", main = true)
		val sessions = listOf(session("plan", shop), session("run", loadTest), session("measure", bench))

		val setup = Setup(projects = listOf("/home/me/shop"), home = "/home/me", hosts = listOf(Host("box", connected = true, home = "/home/it")))

		assertEquals(
			"""
			shop
			├ plan
			shop on box
			└ ⎇ load
			  └ run
			bench on box ⌂ gpu
			└ measure
			""".trimIndent(),
			draw(sessions, listOf(shop, there, loadTest, bench), setup),
		)
	}

	@Test
	fun `tells the same project on a host by where it comes from`() {
		val here = shop.copy(origin = "github.com/me/shop")
		val there = Workspace("box:/srv/web", "box:/srv/web", "main", main = true, origin = "github.com/me/shop")
		val fork = Workspace("box:/home/me/shop", "box:/home/me/shop", "main", main = true, origin = "github.com/you/shop")
		val sessions = listOf(session("plan", here), session("serve", there), session("try", fork))

		val rows = draw(sessions, listOf(here, there, fork), Setup(projects = listOf(here.project), home = "/home/me", hosts = listOf(Host("box", true, "/home/me"))))

		assertEquals("shop\n├ plan\nweb on box\n└ serve\nshop on box\n└ try", rows)
	}

	@Test
	fun `keeps sessions outside every project, and what an agent started under its session`() {
		val stray = session("stray", Workspace("/tmp/x", project = "")).copy(started = listOf("↪ Explore · Trace tabs"))

		assertEquals("other\n└ stray\n  └ ↪ Explore · Trace tabs", draw(listOf(stray), workspaces = emptyList()))
	}

	private fun checkout(path: String) = Workspace(path, path, "main", main = true)

	private fun worktree(of: Workspace, branch: String, parent: Workspace? = null) =
		Workspace("/home/me/trees/$branch", of.project, branch, parent = parent?.path.orEmpty())

	private var started = 0L

	private fun session(name: String, workspace: Workspace, state: State = State.IDLE) =
		Session(id = name, name = name, agent = "claude", workspace = workspace, state = state, created = ++started)

	/** The rows as the TUI draws them, and a folded project with how many sessions it hides. */
	private fun draw(
		sessions: List<Session>,
		workspaces: List<Workspace>,
		setup: Setup = Setup(projects = workspaces.map { it.project }.distinct()),
		toggled: Set<String> = emptySet(),
	): String = treeOf(sessions, workspaces, setup, toggled).joinToString("\n") { (row, depth, on) ->
		val lines = (0..depth).joinToString("") { level ->
			val goesOn = on shr level and 1 != 0

			if (level < depth) (if (goesOn) "│ " else "  ") else (if (goesOn) "├ " else "└ ")
		}

		val text = when (row) {
			is Row.Project -> listOfNotNull(
				row.name,
				row.host.takeIf { it.isNotEmpty() }?.let { "on $it" },
				row.branch.takeIf { it.isNotEmpty() }?.let { "⌂ $it" },
				"▸ ${row.sessions.size}".takeIf { row.folded && !row.bare },
			).joinToString(" ")

			is Row.Worktree -> "⎇ ${row.workspace.name}"
			is Row.Leaf -> row.session.name
			is Row.Started -> row.text
			is Row.More -> "${row.count} more ${row.things}${if (row.count == 1) "" else "s"}"
		}

		lines + text
	}
}
