package io.github.danielperezmartinez.titanssh.terminal

import java.util.zip.Deflater
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking

/**
 * The client's copy of a remote apps session (ADR-0034): windows come and go
 * with the agent's frames, a frame shows only when it ends, and after a
 * reconnection the same windows keep their keys (so their client windows stay).
 */
class RemoteAppsTest {

    private class FakeSurface(override val width: Int, override val height: Int) : ScreenSurface {
        var writes = 0
        override fun write(pixels: IntArray, x: Int, y: Int, w: Int, h: Int) {
            writes++
        }
    }

    private fun fill(window: Long, x: Int, y: Int, w: Int, h: Int, r: Int) =
        AppsFrame.Tile(window, AgentFrame.ScreenTile(x, y, w, h, ScreenCodec.ENCODING_FILL, byteArrayOf(r.toByte(), 0, 0)))

    @Test
    fun a_window_shows_its_frame_when_it_ends() {
        val apps = RemoteApps(newSurface = ::FakeSurface)
        apps.apply(AppsFrame.Window(5, 0, AppsCodec.WINDOW_ACTIVE, "org.kde.konsole", "fish"))
        val w = apps.windows.value.single()
        assertEquals("fish", w.title)
        assertTrue(w.active)
        apps.apply(AppsFrame.Size(5, 100, 80, 0, 20, 100, 60))
        apps.apply(fill(5, 0, 0, 100, 80, 0x10))
        // Nothing shows before the frame ends.
        assertNull(apps.windows.value.single().surface)
        assertEquals(AppsFrame.Ack(5, 1), apps.apply(AppsFrame.FrameEnd(5, 1)))
        val shown = apps.windows.value.single()
        assertEquals(1, shown.frame)
        assertEquals(AppsRect(0, 20, 100, 60), shown.content)
        assertEquals(100, shown.frameWidth)
        assertEquals(0xFF100000.toInt(), apps.pixelAt(shown.key, 50, 50))
        assertEquals(5L, apps.numberOf(shown.key))

        apps.apply(AppsFrame.Shape(5, listOf(AppsRect(60, 40, 40, 40))))
        apps.apply(AppsFrame.FrameEnd(5, 2))
        assertEquals(listOf(AppsRect(60, 40, 40, 40)), apps.windows.value.single().shape)

        apps.apply(AppsFrame.WindowGone(5))
        assertTrue(apps.windows.value.isEmpty())
    }

    @Test
    fun what_the_host_key_showed_stays_shown_after_a_drop() {
        val apps = RemoteApps(newSurface = ::FakeSurface)
        apps.apply(AppsFrame.Shown(true))
        apps.connectionStarted()
        assertTrue(apps.shownOnHost.value)
        apps.forgetShownOnHost()
        assertTrue(!apps.shownOnHost.value)
    }

    @Test
    fun a_dialog_names_its_owner_by_key() {
        val apps = RemoteApps(newSurface = ::FakeSurface)
        apps.apply(AppsFrame.Window(1, 0, 0, "obsidian", "vault"))
        apps.apply(AppsFrame.Window(2, 1, AppsCodec.WINDOW_DIALOG, "obsidian", "Abrir"))
        val (main, dialog) = apps.windows.value
        assertEquals(main.key, dialog.parentKey)
        assertTrue(dialog.dialog)
    }

    @Test
    fun a_reconnection_keeps_the_same_windows() {
        val apps = RemoteApps(newSurface = ::FakeSurface)
        apps.apply(AppsFrame.Window(1, 0, 0, "org.kde.konsole", "fish"))
        apps.apply(AppsFrame.Window(2, 0, 0, "obsidian", "vault"))
        apps.apply(AppsFrame.Window(3, 0, 0, "obsidian", "notes"))
        apps.apply(AppsFrame.Size(1, 10, 10, 0, 0, 10, 10))
        apps.apply(AppsFrame.FrameEnd(1, 1))
        val before = apps.windows.value.associate { it.title to it.key }

        apps.connectionStarted()
        assertTrue(apps.windows.value.all { it.stale && it.number == 0L })
        // The last image stays meanwhile.
        assertEquals(1, apps.windows.value.first { it.title == "fish" }.frame)
        // The new connection numbers them anew, and one of them is gone.
        apps.apply(AppsFrame.Window(1, 0, 0, "obsidian", "notes"))
        apps.apply(AppsFrame.Window(2, 0, 0, "org.kde.konsole", "fish"))
        apps.dropStale()

        val after = apps.windows.value.associate { it.title to it.key }
        assertEquals(setOf("notes", "fish"), after.keys)
        assertEquals(before["notes"], after["notes"])
        assertEquals(before["fish"], after["fish"])
        assertEquals(2L, apps.numberOf(after.getValue("fish")))
    }

    @Test
    fun the_catalog_is_sorted_and_a_bad_one_is_empty() {
        val apps = RemoteApps(newSurface = ::FakeSurface)
        apps.apply(AppsFrame.Catalog("""[{"id":"b","name":"zeta"},{"id":"a","name":"Alfa","icon":"eA==","iconType":"png","extra":1}]""".encodeToByteArray()))
        assertEquals(listOf("a", "b"), apps.catalog.value!!.map { it.id })
        assertEquals("png", apps.catalog.value!!.first().iconType)
        apps.apply(AppsFrame.Catalog("not json".encodeToByteArray()))
        assertEquals(emptyList(), apps.catalog.value)
    }

    @Test
    fun a_notice_shows_until_dismissed() {
        val apps = RemoteApps(newSurface = ::FakeSurface)
        apps.apply(AppsFrame.Notice("E_APP_LAUNCH no"))
        assertEquals("E_APP_LAUNCH no", apps.notice.value)
        apps.dismissNotice()
        assertNull(apps.notice.value)
    }

    @Test
    fun keeps_the_pointer_image_the_agent_sends() {
        val apps = RemoteApps(newSurface = ::FakeSurface)
        assertNull(apps.cursor.value)
        // 2×1: opaque black, half-transparent white (u32 big-endian ARGB).
        val raw = byteArrayOf(0xFF.toByte(), 0, 0, 0, 0x80.toByte(), 0xFF.toByte(), 0xFF.toByte(), 0xFF.toByte())
        val d = Deflater().apply { setInput(raw); finish() }
        val buf = ByteArray(64)
        val packed = buf.copyOf(d.deflate(buf)).also { d.end() }
        assertNull(apps.apply(AgentFrame.CursorShape(2, 1, 1, 0, packed)))
        val c = apps.cursor.value!!
        assertEquals(listOf(2, 1, 1, 0), listOf(c.width, c.height, c.hotX, c.hotY))
        assertEquals(listOf(0xFF000000.toInt(), 0x80FFFFFF.toInt()), c.argb.toList())
        // A hot spot outside the image is brought inside.
        apps.apply(AgentFrame.CursorShape(2, 1, 9, 9, packed))
        assertEquals(1 to 0, apps.cursor.value!!.hotX to apps.cursor.value!!.hotY)
    }

    @Test
    fun a_window_without_a_host_frame_is_bare_and_its_actions_go_out_by_key() = runBlocking {
        val apps = RemoteApps(newSurface = ::FakeSurface)
        apps.apply(AppsFrame.Window(3, 0, AppsCodec.WINDOW_BARE, "obsidian", "vault"))
        val w = apps.windows.value.single()
        assertTrue(w.bare)
        val seen = async(start = CoroutineStart.UNDISPATCHED) { apps.actions.first() }
        apps.apply(AppsFrame.Action(99, AppsCodec.ACTION_MOVE)) // no such window
        apps.apply(AppsFrame.Action(3, AppsCodec.ACTION_MAXIMIZE))
        assertEquals(RemoteWindowAction(w.key, AppsCodec.ACTION_MAXIMIZE), seen.await())
        apps.apply(AppsFrame.Window(3, 0, 0, "obsidian", "vault"))
        assertTrue(!apps.windows.value.single().bare)
    }
}
