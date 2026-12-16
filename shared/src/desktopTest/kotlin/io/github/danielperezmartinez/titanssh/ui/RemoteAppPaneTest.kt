package io.github.danielperezmartinez.titanssh.ui

import io.github.danielperezmartinez.titanssh.terminal.AppsRect
import io.github.danielperezmartinez.titanssh.terminal.RemoteAppWindow
import io.github.danielperezmartinez.titanssh.terminal.RemoteCatalogApp
import io.github.danielperezmartinez.titanssh.terminal.ScreenSurface
import io.github.danielperezmartinez.titanssh.terminal.appMatches
import io.github.danielperezmartinez.titanssh.terminal.topOf
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class RemoteAppPaneTest {
    private val surface = object : ScreenSurface {
        override val width = 1
        override val height = 1
        override fun write(pixels: IntArray, x: Int, y: Int, w: Int, h: Int) = Unit
    }

    private fun window(key: Long, parent: Long? = null, content: AppsRect = AppsRect(0, 0, 10, 10), shape: List<AppsRect> = emptyList()) =
        RemoteAppWindow(key, key, "app", "t", parentKey = parent, content = content, shape = shape, surface = surface)

    @Test
    fun a_touch_lands_on_the_window_under_the_title_bar_of_the_frame() {
        // The client area starts 30 pixels down the frame, below KWin's title bar.
        val pane = RemoteAppPane(1080f, 2160f, AppsRect(0, 30, 360, 720))
        assertEquals(3f, pane.scale)
        assertEquals(0 to 30, pane.toFrame(0f, 0f))
        assertEquals(100 to 230, pane.toFrame(300f, 600f))
        assertEquals(359 to 749, pane.toFrame(5000f, 5000f))
        assertEquals(-90f, pane.top)
    }

    @Test
    fun a_window_drawn_for_the_phone_shows_pixel_by_pixel() {
        // 1080 pixels at 2.625 are 411 dp, which are 1079 pixels.
        val pane = RemoteAppPane(1080f, 2205f, AppsRect(0, 95, 1079, 2205))
        assertEquals(1f, pane.scale)
        assertEquals(pane.left, kotlin.math.round(pane.left))
        assertEquals(-95f, pane.top)
        assertEquals(2f, RemoteAppPane(1080f, 2205f, AppsRect(0, 95, 1079, 2205), zoom = 2f).scale)
    }

    @Test
    fun an_open_menu_that_sticks_out_grows_what_is_shown() {
        val w = window(1, content = AppsRect(0, 30, 360, 720), shape = listOf(AppsRect(360, 60, 200, 300)))
        assertEquals(AppsRect(0, 30, 560, 720), w.shownArea())
    }

    @Test
    fun a_pinch_keeps_what_is_under_the_fingers() {
        val pane = RemoteAppPane(1000f, 1000f, AppsRect(0, 0, 500, 500))
        val before = pane.toFrame(600f, 600f)
        val zoomed = pane.pinched(600f, 600f, 600f, 600f, 2f, 8f)
        assertEquals(2f, zoomed.zoom)
        assertEquals(before, zoomed.toFrame(600f, 600f))
    }

    @Test
    fun a_pan_stops_at_the_edge_and_comes_back_at_once() {
        val zoomed = RemoteAppPane(1000f, 1000f, AppsRect(0, 0, 500, 500), zoom = 2f)
        val edge = zoomed.pinched(0f, 0f, 5000f, 0f, 1f, 8f)
        assertEquals(0, edge.toFrame(0f, 500f).first)
        assertEquals(25, edge.pinched(100f, 0f, 0f, 0f, 1f, 8f).toFrame(0f, 500f).first)
    }

    @Test
    fun the_host_window_takes_the_phone_size_in_dp() {
        assertEquals(412 to 800, phoneWindowSize(1236, 2400, 3f))
        assertNull(phoneWindowSize(1236, 90, 3f))
    }

    @Test
    fun the_last_dialog_shows_over_its_window() {
        val list = listOf(window(1), window(2, parent = 1), window(3), window(4, parent = 2))
        assertEquals(4, list.topOf(1)?.key)
        assertEquals(3, list.topOf(3)?.key)
        assertNull(list.topOf(9))
    }

    @Test
    fun a_window_matches_its_app_by_id_or_class() {
        val catalog = listOf(RemoteCatalogApp("org.kde.konsole", wmClass = "konsole"))
        assertTrue(appMatches("org.kde.konsole", catalog, "Konsole"))
        assertTrue(appMatches("org.kde.konsole", null, "org.kde.konsole"))
        assertFalse(appMatches("org.kde.konsole", catalog, "obsidian"))
    }
}
