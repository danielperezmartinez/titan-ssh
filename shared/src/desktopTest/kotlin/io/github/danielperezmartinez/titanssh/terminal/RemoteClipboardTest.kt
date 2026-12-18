package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.config.ClipboardMode
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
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
            image = ClipImage.None
            origin = null
            copies++
        }

        var image: ClipImage = ClipImage.None

        fun copyImage(i: ClipImage) {
            text = null
            image = i
            origin = null
            copies++
        }

        override fun state(): ClipState? {
            val kinds = (if (text != null) AppsCodec.CLIP_TEXT else 0) or (if (image != ClipImage.None) AppsCodec.CLIP_IMAGE else 0)
            return if (kinds == 0) null else ClipState(copies.toString(), origin, kinds)
        }
        override fun readImage() = image.also { reads++ }
        override fun writeImage(png: ByteArray, origin: String): Boolean {
            copyImage(ClipImage.Png(png))
            this.origin = origin
            return true
        }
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

    private fun TestScope.session(id: String = "a", mode: ClipboardMode = ClipboardMode.AUTO): RemoteClipboard {
        val dispatcher = UnconfinedTestDispatcher(testScheduler)
        val c = RemoteClipboard(id, sent::add, notices::add, dispatcher, time, mode) { clip }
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
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipOffer()), taken())
        c.focus(1, false)
        c.focus(2, true)
        assertEquals(emptyList(), taken(), "nothing new was copied")
        assertEquals(0, clip.reads)
        c.receive(AppsFrame.ClipGet())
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
        c.receive(AppsFrame.ClipGet())
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipText("para el host")), taken(), "offered already")
        clip.copy("contraseña")
        c.receive(AppsFrame.ClipGet())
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
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipOffer()), taken())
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
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipOffer()), taken())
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
        c.receive(AppsFrame.ClipGet())
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipText("")), taken())
        assertEquals(1, notices.size)
    }

    private val ready6 = AppsFrame.Ready(6, AppsCodec.READY_CLIPBOARD)

    /** [n] bytes that start as a PNG of [width]×[height] does. */
    private fun png(n: Int, width: Int = 4, height: Int = 3): ByteArray {
        val head = byteArrayOf(0x89.toByte(), 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 13, 0x49, 0x48, 0x44, 0x52)
        fun be(v: Int) = byteArrayOf((v ushr 24).toByte(), (v ushr 16).toByte(), (v ushr 8).toByte(), v.toByte())
        return (head + be(width) + be(height)).copyOf(n).also { for (i in 24 until n) it[i] = (i * 7).toByte() }
    }

    private fun image(from: Int = 0, id: Long = 5) = AppsFrame.ClipGet(AppsCodec.CLIP_IMAGE, id, from.toLong())

    @Test
    fun an_image_goes_in_the_pieces_the_host_asks_for() = runTest {
        val c = session()
        val png = png(AppsCodec.CLIP_PIECE + 10)
        clip.copyImage(ClipImage.Png(png))
        c.receive(ready6)
        c.focus(1, true)
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipOffer(AppsCodec.CLIP_IMAGE)), taken())
        assertEquals(0, clip.reads)
        c.receive(image())
        val one = taken().single() as AppsFrame.ClipData
        clip.copy("otra cosa")
        c.receive(image(one.bytes.size))
        var all = one.bytes + (taken().single() as AppsFrame.ClipData).bytes
        while (all.size < png.size) {
            c.receive(image(all.size))
            val next = taken().single() as AppsFrame.ClipData
            assertEquals(png.size.toLong(), next.total)
            all += next.bytes
        }
        assertContentEquals(png, all)
        assertEquals(1, clip.reads, "read once, at the first piece")
        c.receive(image(id = 6))
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipData(6, 0, 0, ByteArray(0))), taken(), "no image any more")
    }

    @Test
    fun the_pieces_follow_the_link() {
        assertEquals(128 * 1024, pieceSize(pieceSize(0, 0), 50))
        assertEquals(AppsCodec.CLIP_PIECE, pieceSize(AppsCodec.CLIP_PIECE, 50))
        assertEquals(64 * 1024, pieceSize(64 * 1024, 450))
        assertEquals(32 * 1024, pieceSize(64 * 1024, 900))
        assertEquals(32 * 1024, pieceSize(32 * 1024, 900))
    }

    @Test
    fun an_older_agent_is_offered_only_text() = runTest {
        val c = session()
        clip.copyImage(ClipImage.Png(png(40)))
        c.receive(ready)
        c.focus(1, true)
        assertEquals(emptyList(), taken())
    }

    @Test
    fun an_image_too_big_is_told_not_sent() = runTest {
        val c = session()
        clip.copyImage(ClipImage.TooBig)
        c.receive(ready6)
        c.focus(1, true)
        taken()
        c.receive(image())
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipData(5, 0, 0, ByteArray(0))), taken())
        assertEquals(1, notices.size)
    }

    @Test
    fun an_image_of_the_host_is_asked_for_and_kept_here() = runTest {
        val c = session()
        val png = png(100)
        c.receive(ready6)
        c.receive(AppsFrame.ClipOffer(AppsCodec.CLIP_IMAGE, 3, 100))
        assertEquals(emptyList(), taken(), "nobody is in the windows")
        c.focus(1, true)
        c.receive(AppsFrame.ClipOffer(AppsCodec.CLIP_IMAGE, 4, 100))
        assertEquals(listOf<AgentFrame>(image(0, 4)), taken())
        c.receive(AppsFrame.ClipData(3, 100, 0, png)) // of another
        c.receive(AppsFrame.ClipData(4, 100, 0, png.copyOf(60)))
        assertEquals(listOf<AgentFrame>(image(60, 4)), taken())
        c.receive(AppsFrame.ClipData(4, 100, 60, png.copyOfRange(60, 100)))
        assertContentEquals(png, (clip.image as ClipImage.Png).bytes)
        c.focus(1, false)
        c.focus(1, true)
        assertEquals(emptyList(), taken(), "it does not go back")
    }

    @Test
    fun a_text_copied_after_an_image_wins() = runTest {
        val c = session()
        c.receive(ready6)
        c.focus(1, true)
        c.receive(AppsFrame.ClipOffer(AppsCodec.CLIP_IMAGE, 4, 100))
        c.receive(AppsFrame.ClipText("después"))
        c.receive(AppsFrame.ClipData(4, 100, 0, png(100)))
        assertEquals("después", clip.text)
    }

    @Test
    fun an_image_that_unfolds_to_too_much_is_refused() = runTest {
        val c = session()
        c.receive(ready6)
        c.focus(1, true)
        c.receive(AppsFrame.ClipOffer(AppsCodec.CLIP_IMAGE, 4, 100))
        c.receive(AppsFrame.ClipData(4, 100, 0, png(100, 60_000, 60_000)))
        assertEquals(ClipImage.None, clip.image)
        assertEquals(1, notices.size)
        // More than the protocol takes.
        taken()
        c.receive(AppsFrame.ClipOffer(AppsCodec.CLIP_IMAGE, 5, AppsCodec.MAX_CLIP_IMAGE + 1L))
        assertEquals(emptyList(), taken())
    }

    @Test
    fun the_text_stays_out_of_the_logs() {
        assertFalse("secreto" in AppsFrame.ClipText("secreto").toString())
    }

    private val readyManual = AppsFrame.Ready(6, AppsCodec.READY_CLIPBOARD or AppsCodec.READY_CLIP_MANUAL)

    @Test
    fun manual_offers_nothing_on_focus_and_gives_only_what_was_sent() = runTest {
        val c = session(mode = ClipboardMode.MANUAL)
        c.receive(readyManual)
        clip.copy("secreto")
        c.focus(1, true)
        assertEquals(emptyList(), taken())
        c.receive(AppsFrame.ClipGet())
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipText("")), taken(), "not chosen, even in the windows")
        assertTrue(c.sendToHost())
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipOffer(AppsCodec.CLIP_TEXT)), taken())
        c.receive(AppsFrame.ClipGet())
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipText("secreto")), taken())
        clip.copy("otro")
        c.receive(AppsFrame.ClipGet())
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipText("")), taken(), "copied after sending")
    }

    @Test
    fun manual_shows_the_host_copy_and_brings_it_only_when_asked() = runTest {
        val c = session(mode = ClipboardMode.MANUAL)
        c.receive(readyManual)
        c.focus(1, true)
        val text = "del host ñ".encodeToByteArray()
        c.receive(AppsFrame.ClipOffer(AppsCodec.CLIP_TEXT, 7, text.size.toLong()))
        assertEquals(emptyList(), taken())
        assertEquals(HostClip(AppsCodec.CLIP_TEXT, text.size.toLong()), c.host.value)
        assertNull(clip.text)
        c.bring()
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipGet(AppsCodec.CLIP_TEXT, 7)), taken())
        c.receive(AppsFrame.ClipData(7, text.size.toLong(), 0, text.copyOf(4)))
        assertEquals(ClipTransfer(false, 4, text.size.toLong()), c.transfer.value)
        assertEquals(listOf<AgentFrame>(AppsFrame.ClipGet(AppsCodec.CLIP_TEXT, 7, 4)), taken())
        c.receive(AppsFrame.ClipData(7, text.size.toLong(), 4, text.copyOfRange(4, text.size)))
        assertEquals("del host ñ", clip.text)
        assertTrue(c.host.value!!.here)
        assertNull(c.transfer.value)
        c.focus(1, false)
        c.focus(1, true)
        assertEquals(emptyList(), taken(), "it does not go back")
    }

    @Test
    fun manual_with_an_agent_that_does_not_keep_to_it_shares_nothing() = runTest {
        val c = session(mode = ClipboardMode.MANUAL)
        c.receive(AppsFrame.Ready(6, AppsCodec.READY_CLIPBOARD))
        c.focus(1, true)
        c.receive(AppsFrame.ClipText("sin pedirlo"))
        assertNull(clip.text)
        clip.copy("aquí")
        assertFalse(c.sendToHost())
        assertEquals(emptyList(), taken())
        assertEquals(1, notices.size)
    }

    @Test
    fun automatic_keeps_a_text_copied_while_away_for_the_panel() = runTest {
        val c = session()
        c.receive(ready6)
        c.receive(AppsFrame.ClipText("luego"))
        assertNull(clip.text)
        assertEquals(HostClip(AppsCodec.CLIP_TEXT, 5), c.host.value)
        c.bring()
        assertEquals("luego", clip.text)
        assertTrue(c.host.value!!.here)
    }
}
