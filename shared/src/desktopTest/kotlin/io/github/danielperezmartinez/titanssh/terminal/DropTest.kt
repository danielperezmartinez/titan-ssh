package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.sftp.UploadReader
import io.github.danielperezmartinez.titanssh.sftp.UploadSource
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** The drop frames keep to the same bytes as `agent/internal/protocol/drop_test.go`, and [RemoteDrop] gives the pieces. */
class DropTest {
    private fun hex(b: ByteArray) = b.joinToString("") { "%02x".format(it) }
    private fun unhex(s: String) = ByteArray(s.length / 2) { s.substring(it * 2, it * 2 + 2).toInt(16).toByte() }

    @Test
    fun frames_match_the_agents_bytes() {
        val golden = listOf<Pair<AgentFrame, String>>(
            DropFrame.Drop(1, 7, 300, 2, listOf(DropItem(DropCodec.TEXT, 3), DropItem(DropCodec.FILE, 5, "a/b"))) to
                "3c00000027" + "00000001" + "00000007" + "012c" + "0002" + "0002" +
                "01" + "0000000000000003" + "0000" + "02" + "0000000000000005" + "0003" + "612f62",
            DropFrame.Get(1, 2, 65536) to "3d0000000e" + "00000001" + "0002" + "0000000000010000",
            DropFrame.Data(1, 0, 0, "hi".encodeToByteArray()) to "3e00000010" + "00000001" + "0000" + "0000000000000000" + "6869",
            DropFrame.Done(1, DropCodec.SAVED, "/d") to "3f00000007" + "00000001" + "02" + "2f64",
            DropFrame.Cancel(9) to "4000000004" + "00000009",
            DropFrame.DragOut(DropCodec.DRAG_OUT_ID or 1) to "4100000004" + "80000001",
            DropFrame.Offer(DropCodec.DRAG_OUT_ID or 1, listOf(DropItem(DropCodec.TEXT, 2))) to
                "4200000019" + "80000001" + "00000000" + "0000" + "0000" + "0001" + "01" + "0000000000000002" + "0000",
            AppsFrame.Hello(7, 0, listOf("a"), clipboard = true, drop = true) to "170000000407000661",
        )
        for ((frame, wire) in golden) {
            assertEquals(wire, hex(AgentProtocol.encode(frame)), "encode $frame")
            assertEquals(listOf(frame), AgentProtocol.FrameDecoder().feed(unhex(wire)), "decode $wire")
        }
    }

    private class Bytes(override val name: String, val data: ByteArray) : UploadSource {
        override val size: Long = data.size.toLong()
        override fun open(offset: Long): UploadReader {
            var at = offset.toInt()
            return object : UploadReader {
                override fun read(buffer: ByteArray): Int {
                    if (at >= data.size) return -1
                    val n = minOf(buffer.size, data.size - at)
                    data.copyInto(buffer, 0, at, at + n)
                    at += n
                    return n
                }
                override fun close() = Unit
            }
        }
    }

    @Test
    fun gives_every_piece_and_ends_with_the_agents_answer() = runBlocking {
        val sent = LinkedBlockingQueue<AgentFrame>()
        val notices = LinkedBlockingQueue<String>()
        val drop = RemoteDrop(send = { sent.put(it) }, notify = { notices.put(it) }, io = Dispatchers.Default)
        val job = launch(Dispatchers.Default) { drop.run() }
        val data = ByteArray(300_000) { it.toByte() }
        assertTrue(!drop.drop(1, 2, 3, listOf(Dropped.Text("x"))), "before READY_DROP")
        drop.ready(AppsCodec.READY_DROP)
        assertTrue(drop.drop(4, 10, 20, listOf(Dropped.Text("hola"), Dropped.Folder("d"), Dropped.File("d/f.bin", Bytes("f.bin", data)))))
        val start = sent.poll(2, TimeUnit.SECONDS) as DropFrame.Drop
        assertEquals(listOf(DropItem(DropCodec.TEXT, 4), DropItem(DropCodec.FOLDER, 0, "d"), DropItem(DropCodec.FILE, 300_000, "d/f.bin")), start.items)
        assertEquals(Triple(4L, 10, 20), Triple(start.window, start.x, start.y))
        drop.receive(DropFrame.Get(start.id, 0, 0))
        assertEquals("hola", (sent.poll(2, TimeUnit.SECONDS) as DropFrame.Data).bytes.decodeToString())
        val got = java.io.ByteArrayOutputStream()
        while (got.size() < data.size) {
            drop.receive(DropFrame.Get(start.id, 2, got.size().toLong()))
            val piece = sent.poll(2, TimeUnit.SECONDS) as DropFrame.Data
            assertEquals(got.size().toLong(), piece.at)
            assertTrue(piece.bytes.size in 1..AppsCodec.CLIP_PIECE)
            got.write(piece.bytes)
        }
        assertContentEquals(data, got.toByteArray())
        assertEquals(300_004L, drop.progress.value?.sent)
        drop.receive(DropFrame.Done(start.id, DropCodec.REFUSED))
        withTimeout(2000) { while (drop.progress.value != null) kotlinx.coroutines.delay(5) }
        assertTrue(notices.poll(2, TimeUnit.SECONDS)!!.contains("no acepta"))
        job.cancel()
    }

    @Test
    fun takes_a_drag_out_and_reads_its_items() = runBlocking {
        val sent = LinkedBlockingQueue<AgentFrame>()
        val drop = RemoteDrop(send = { sent.put(it) }, io = Dispatchers.Default)
        val job = launch(Dispatchers.Default) { drop.run() }
        drop.ready(AppsCodec.READY_DROP)
        val asked = async(Dispatchers.Default) { drop.dragOut() }
        val out = sent.poll(2, TimeUnit.SECONDS) as DropFrame.DragOut
        assertTrue(out.id and DropCodec.DRAG_OUT_ID != 0L)
        val data = ByteArray(5000) { it.toByte() }
        drop.receive(DropFrame.Offer(out.id, listOf(DropItem(DropCodec.FILE, data.size.toLong(), "a.bin"))))
        val offer = asked.await()!!
        val got = java.io.ByteArrayOutputStream()
        val reading = async(Dispatchers.Default) { drop.read(offer, 0) { got.write(it) } }
        var at = 0
        while (at < data.size) {
            val get = sent.poll(2, TimeUnit.SECONDS) as DropFrame.Get
            assertEquals(at.toLong(), get.at)
            val n = minOf(2000, data.size - at)
            drop.receive(DropFrame.Data(get.id, get.item, get.at, data.copyOfRange(at, at + n)))
            at += n
        }
        assertTrue(reading.await())
        assertContentEquals(data, got.toByteArray())
        drop.release(offer)
        assertEquals(DropFrame.Cancel(out.id), sent.poll(2, TimeUnit.SECONDS))
        // Nothing dragged: no offer.
        val none = async(Dispatchers.Default) { drop.dragOut() }
        val second = sent.poll(2, TimeUnit.SECONDS) as DropFrame.DragOut
        drop.receive(DropFrame.Offer(second.id, emptyList()))
        assertNull(none.await())
        job.cancel()
    }

    @Test
    fun refuses_more_than_a_gigabyte() = runBlocking {
        val notices = LinkedBlockingQueue<String>()
        val sent = LinkedBlockingQueue<AgentFrame>()
        val drop = RemoteDrop(send = { sent.put(it) }, notify = { notices.put(it) }, io = Dispatchers.Default)
        val job = launch(Dispatchers.Default) { drop.run() }
        drop.ready(AppsCodec.READY_DROP)
        val big = object : UploadSource {
            override val name = "big"
            override val size = DropCodec.MAX_DROP + 1
            override fun open(offset: Long): UploadReader = error("not read")
        }
        drop.drop(1, 0, 0, listOf(Dropped.File("big", big)))
        assertTrue(notices.poll(2, TimeUnit.SECONDS)!!.contains("1 GB"))
        assertNull(sent.poll(100, TimeUnit.MILLISECONDS))
        job.cancel()
    }
}
