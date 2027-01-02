package pando.screens.sessions

import pando.data.Here
import pando.data.Host
import pando.data.Machine
import pando.data.Session
import pando.data.SessionState
import pando.data.Setup
import pando.data.Workspace
import pando.data.json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class SessionTreeTest {
	private val shop = checkout("/home/me/shop")
	private val login = worktree(shop, "login")
	private val docs = checkout("/home/me/docs")

	@Test
	fun `hangs the sessions of a checkout on the project, those of its worktrees under these`() {
		val sessions = listOf(session("fix", login), session("plan", shop), session("old", login, SessionState.ASLEEP))

		assertEquals(
			"""
			shop
			├ plan
			└ ⎇ login
			  ├ fix
			  └ old
			""".trimIndent(),
			draw(machine(sessions, listOf(shop, login))),
		)
	}

	@Test
	fun `puts a worktree made from another one under it, the ones nobody works in behind a count`() {
		val mobile = worktree(shop, "mobile", parent = login)
		val spare = worktree(shop, "spare")
		val sessions = listOf(session("phone", mobile), session("fix", login), session("plan", shop))
		val machine = machine(sessions, listOf(shop, mobile, login, spare))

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
			draw(machine),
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
			draw(machine, toggled = setOf("more:/home/me/shop")),
		)
	}

	@Test
	fun `shows each worktree once when two name each other`() {
		val a = worktree(shop, "a").copy(parent = "/home/me/trees/b")
		val b = worktree(shop, "b").copy(parent = "/home/me/trees/a")

		val sessions = listOf(session("one", a), session("two", b))

		assertEquals(
			"""
			shop
			└ ⎇ a
			  ├ one
			  └ ⎇ b
			    └ two
			""".trimIndent(),
			draw(machine(sessions, listOf(shop, a, b))),
		)
	}

	@Test
	fun `keeps the projects at work and the pinned ones on top, in the user's order`() {
		val blog = checkout("/home/me/Blog")
		val sessions = listOf(session("nap", shop, SessionState.ASLEEP), session("write", docs), session("later", blog, SessionState.FLAG))
		val workspaces = listOf(shop, docs, blog, checkout("/home/me/attic"), checkout("/home/me/notes"))

		val setup = setup(
			"projects" to listOf("/home/me/shop", "/home/me/notes", "/home/me/docs", "/home/me/Blog", "/home/me/attic"),
			"spaces_pinned" to listOf("/home/me/notes"),
		)

		val machine = machine(sessions, workspaces, setup)

		assertEquals(
			"""
			notes
			docs
			└ write
			Blog
			└ later
			2 more projects
			""".trimIndent(),
			draw(machine),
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
			draw(machine, toggled = setOf("more:")),
		)
	}

	@Test
	fun `folds what is folded there, unless the phone has it the other way`() {
		val sessions = listOf(session("plan", shop), session("write", docs))
		val setup = setup("projects" to listOf("/home/me/shop", "/home/me/docs"), "spaces_folded" to listOf("/home/me/shop"))
		val machine = machine(sessions, listOf(shop, docs), setup)

		assertEquals("shop ▸ 1\ndocs\n└ write", draw(machine))
		assertEquals("shop\n└ plan\ndocs ▸ 1", draw(machine, toggled = setOf("/home/me/shop", "/home/me/docs")))
	}

	@Test
	fun `sets a project apart from the rows that hang above it, not from a folded one`() {
		val blog = checkout("/home/me/blog")
		val sessions = listOf(session("plan", shop), session("write", docs), session("post", blog))
		val setup = setup("projects" to listOf(shop.path, docs.path, blog.path), "spaces_folded" to listOf(docs.path))
		val rows = treeOf(machine(sessions, listOf(shop, docs, blog), setup), toggled = emptySet(), search = "")

		assertEquals(listOf(docs.path), rows.filter { it.apart }.map { it.item.key })
	}

	@Test
	fun `finds what has every word, whatever its accents and separators, in what is folded too`() {
		val sessions = listOf(session("Zmazané_pravidlá", login), session("plan", shop), session("write", docs, SessionState.ASLEEP))
		val setup = setup("projects" to listOf(shop.path, docs.path), "spaces_folded" to listOf(shop.path))
		val machine = machine(sessions, listOf(shop, login, docs), setup)

		assertEquals("shop\n└ ⎇ login\n  └ Zmazané_pravidlá", draw(machine, search = "pravidla zmaz"))
		assertEquals("docs\n└ write", draw(machine, search = "WRI-te"))
		assertEquals("", draw(machine, search = "plan write"))
	}

	@Test
	fun `finds all that hangs under what has the words`() {
		val spare = worktree(shop, "spare")
		val sessions = listOf(session("plan", shop), session("fix", login), session("shopping", docs))
		val machine = machine(sessions, listOf(shop, login, spare, docs))

		assertEquals("shop\n├ plan\n├ ⎇ login\n│ └ fix\n└ ⎇ spare\ndocs\n└ shopping", draw(machine, search = "shop"))
		assertEquals("shop\n└ ⎇ login\n  └ fix", draw(machine, search = "shop login"))
	}

	@Test
	fun `keeps a project that was opened behind the count open once it is on top`() {
		val opened = setOf("more:", "open:/home/me/docs")
		val asleep = machine(listOf(session("write", docs, SessionState.ASLEEP)), listOf(docs))
		val awake = machine(listOf(session("write", docs)), listOf(docs))

		assertEquals("1 more project\ndocs\n└ write", draw(asleep, opened))
		assertEquals("docs\n└ write", draw(awake, opened))
	}

	@Test
	fun `has a session in one place, whatever its worktree was and became`() {
		val fix = session("fix", Workspace(login.path, project = ""))

		assertEquals("shop\n└ ⎇ login\n  └ fix", draw(machine(listOf(fix), listOf(shop, login))))
		assertEquals("shop\n└ ⎇ login\n  └ fix\n1 more project", draw(machine(listOf(fix), listOf(shop, login, checkout(login.path)))))
	}

	@Test
	fun `ranks an exit somebody saw under a quiet session, one nobody saw and a flag with what is done`() {
		val exit = session("build", shop, SessionState.EXITED)
		val done = session("fix", shop, SessionState.DONE)

		assertTrue(exit.rank > session("plan", shop).rank)
		assertEquals(done.rank, exit.copy(unseen = true).rank)
		assertEquals(done.rank, session("later", shop, SessionState.FLAG).rank)
	}

	@Test
	fun `lists a project of several machines once, over what each has`() {
		val there = Workspace("box:/home/it/shop", "box:/home/it/shop", "main", main = true)
		val loadTest = Workspace("box:/home/it/trees/load", there.project, "load")
		val bench = Workspace("box:/home/it/bench", "box:/home/it/bench", "gpu", main = true)
		val sessions = listOf(session("plan", shop), session("run", loadTest), session("measure", bench))

		val setup = setup("projects" to listOf("/home/me/shop"), hosts = listOf(box(home = "/home/it")))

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
			draw(machine(sessions, listOf(shop, there, loadTest, bench), setup)),
		)
	}

	@Test
	fun `tells the same project on a host by where it comes from`() {
		val here = shop.copy(origin = "github.com/me/shop")
		val there = Workspace("box:/srv/web", "box:/srv/web", "main", main = true, origin = "github.com/me/shop")
		val fork = Workspace("box:/home/me/shop", "box:/home/me/shop", "main", main = true, origin = "github.com/you/shop")
		val sessions = listOf(session("plan", here), session("serve", there), session("try", fork))

		val setup = setup("projects" to listOf(here.project), hosts = listOf(box(home = "/home/me")))

		assertEquals("shop\n├ plan\nweb on box\n└ serve\nshop on box\n└ try", draw(machine(sessions, listOf(here, there, fork), setup)))
	}

	@Test
	fun `keeps sessions outside every project, and what an agent started under its session`() {
		val stray = session("stray", Workspace("/tmp/x", project = "")).copy(started = listOf("↪ Explore · Trace tabs"))

		assertEquals("other\n└ stray\n  └ ↪ Explore · Trace tabs", draw(machine(listOf(stray), workspaces = emptyList())))
	}

	private fun checkout(path: String) = Workspace(path, path, "main", main = true)

	private fun worktree(of: Workspace, branch: String, parent: Workspace? = null) =
		Workspace("/home/me/trees/$branch", of.project, branch, parent = parent?.path.orEmpty())

	private var started = 0L

	private fun session(name: String, workspace: Workspace, state: SessionState = SessionState.IDLE) =
		Session(id = name, name = name, agent = "claude", workspace = workspace, state = state, created = ++started)

	private fun box(home: String) = Host(json("name" to "box", "state" to "connected", "home" to home))

	private fun setup(vararg state: Pair<String, List<String>>, hosts: List<Host> = emptyList()) = Setup(json(*state), hosts, Here("/home/me"))

	private fun machine(
		sessions: List<Session>,
		workspaces: List<Workspace>,
		setup: Setup = setup("projects" to workspaces.map { it.project }.distinct()),
	) = Machine(sessions, workspaces, setup)

	/** The rows as the TUI draws them, and a folded project with how many sessions it hides. */
	private fun draw(machine: Machine, toggled: Set<String> = emptySet(), search: String = ""): String =
		treeOf(machine, toggled, search).joinToString("\n") { (row, depth, on) -> lineOf(row, depth, on) }

	private fun lineOf(row: TreeItem, depth: Int, on: Int): String {
		val lines = (0..depth).joinToString("") { level ->
			val goesOn = on shr level and 1 != 0

			if (level < depth) (if (goesOn) "│ " else "  ") else (if (goesOn) "├ " else "└ ")
		}

		val text = when (row) {
			is TreeItem.Project -> listOfNotNull(
				row.name,
				row.host.takeIf { it.isNotEmpty() }?.let { "on $it" },
				row.branch.takeIf { it.isNotEmpty() }?.let { "⌂ $it" },
				"▸ ${row.sessions.size}".takeIf { row.folded && row.sessions.isNotEmpty() },
			).joinToString(" ")

			is TreeItem.Worktree -> "⎇ ${row.workspace.name}"
			is TreeItem.Leaf -> row.session.name
			is TreeItem.Started -> row.text
			is TreeItem.More -> "${row.count} more ${row.things}${if (row.count == 1) "" else "s"}"
		}

		return lines + text
	}
}
