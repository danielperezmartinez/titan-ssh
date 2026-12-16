package io.github.danielperezmartinez.titanssh.terminal

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TestTimeSource

@OptIn(ExperimentalCoroutinesApi::class)
class RemoteClipboardTest {
    private class Clip : LocalClipboard {
        var text: String? = null
        var origin: String? = null
        var copies = 0
        var reads = 0

        fun copy(s: String) {
            text = s
            origin = null
            copies++
        }

        override fun state() = text?.let { ClipState(copies.toString(), origin) }
        override fun read(): String? = text.also { reads++ }
        override fun write(text: String, origin: String) {
            copy(text)
            this.origin = origin
        }
    }

    private val clip = Clip()
    private val sent = mutableListOf<AgentFrame>()
    private val notices = mutableListOf<String>()
    private val time = TestTimeSource()

    private fun TestScope.session(id: String = "a"): RemoteClipboard {
        val dispatcher = UnconfinedTestDispatcher(testScheduler)
        val c = RemoteClipboard(id, sent::add, notices::add, dispatcher, time) { clip }
        backgroundScope.launch(dispatcher) { c.run() }
        return c
    }

    private val ready = AppsFrame.Ready(4, AppsCodec.READY_CLIPBOARD)

    private fun taken(): List<AgentFrame> = sent.toList().also { sent.clear() }

    @Test
    fun a_copy_is_offered_once_and_read_only_when_pasted() = runTest {
        val c = session()
        clip.copy("año")
        c.focus(1, true)
        assertEquals(emptyList(), taken(), "before the agent is ready")
        c.receive(ready)
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipOffer), taken())
        c.focus(1, false)
        c.focus(2, true)
        assertEquals(emptyList(), taken(), "nothing new was copied")
        assertEquals(0, clip.reads)
        c.receive(AppsFrame.ClipGet)
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipText("año")), taken())
    }

    @Test
    fun what_is_copied_away_from_the_windows_does_not_go() = runTest {
        val c = session()
        clip.copy("para el host")
        c.receive(ready)
        c.focus(1, true)
        c.focus(1, false)
        taken()
        c.receive(AppsFrame.ClipGet)
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipText("para el host")), taken(), "offered already")
        clip.copy("contraseña")
        c.receive(AppsFrame.ClipGet)
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipText("")), taken())
    }

    @Test
    fun a_copy_of_the_host_does_not_go_back_to_it_but_goes_to_another() = runTest {
        val a = session("a")
        val b = session("b")
        a.receive(ready)
        b.receive(ready)
        a.focus(1, true)
        a.receive(AppsFrame.ClipText("del host"))
        assertEquals("del host", clip.text)
        a.focus(1, false)
        a.focus(1, true)
        assertEquals(emptyList(), taken())
        b.focus(7, true)
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipOffer), taken())
    }

    @Test
    fun a_copy_at_the_host_leaves_this_clipboard_alone_when_nobody_is_in_the_windows() = runTest {
        val c = session()
        c.receive(ready)
        clip.copy("mío")
        c.receive(AppsFrame.ClipText("suyo"))
        assertEquals("mío", clip.text)
        c.focus(1, true)
        c.focus(1, false)
        time += 1.seconds
        c.receive(AppsFrame.ClipText("justo al salir"))
        assertEquals("justo al salir", clip.text)
        time += 5.seconds
        c.receive(AppsFrame.ClipText("tarde"))
        assertEquals("justo al salir", clip.text)
    }

    @Test
    fun a_new_connection_gets_the_offer_again_and_one_that_does_not_share_gets_none() = runTest {
        val c = session()
        clip.copy("x")
        c.focus(1, true)
        c.receive(ready)
        taken()
        c.connecting()
        c.receive(ready)
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipOffer), taken())
        c.connecting()
        c.receive(AppsFrame.Ready(4, 0))
        assertEquals(emptyList(), taken())
    }

    @Test
    fun a_text_too_long_is_told_not_sent() = runTest {
        val c = session()
        clip.copy("ñ".repeat(AppsCodec.MAX_CLIP_TEXT / 2 + 1))
        c.receive(ready)
        c.focus(1, true)
        taken()
        c.receive(AppsFrame.ClipGet)
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipText("")), taken())
        assertEquals(1, notices.size)
    }

    @Test
    fun the_text_stays_out_of_the_logs() {
        assertFalse("secreto" in AppsFrame.ClipText("secreto").toString())
    }
}
