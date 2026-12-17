package io.github.danielperezmartinez.titanssh.terminal

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

/**
 * The remote apps frames (ADR-0034): the wire bytes match the agent's, the
 * same hex strings as `agent/internal/protocol/apps_test.go`.
 */
class AppsFramesTest {

    private fun hex(b: ByteArray) = b.joinToString("") { "%02x".format(it) }

    private fun unhex(s: String) = ByteArray(s.length / 2) { s.substring(it * 2, it * 2 + 2).toInt(16).toByte() }

    @Test
    fun frames_match_the_agents_bytes() {
        val golden = listOf(
            AppsFrame.Hello(1, ScreenCodec.QUALITY_AUTO, listOf("a", "b")) to "170000000501ff610a62",
            AppsFrame.Hello(2, ScreenCodec.QUALITY_AUTO, listOf("a", "b"), hover = true) to "170000000602ff01610a62",
            AppsFrame.Catalog() to "1800000000",
            AppsFrame.Window(7, 0, AppsCodec.WINDOW_ACTIVE, "ab", "T") to "190000000e00000007000000000100026162" + "54",
            AppsFrame.WindowGone(7) to "1a0000000400000007",
            AppsFrame.Size(1, 800, 600, 0, 28, 800, 572) to "1b000000100000000103200258000000" + "1c0320023c",
            AppsFrame.Tile(2, AgentFrame.ScreenTile(64, 0, 64, 32, ScreenCodec.ENCODING_FILL, byteArrayOf(1, 2, 3))) to
                "1c000000100000000200400000004000200001" + "0203",
            AppsFrame.FrameEnd(3, 9) to "1d000000080000000300000009",
            AppsFrame.Ack(3, 9) to "1e000000080000000300000009",
            AppsFrame.Pointer(4, 300, 2) to "1f0000000800000004012c0002",
            AppsFrame.Focus(5) to "200000000400000005",
            AppsFrame.Close(5) to "210000000400000005",
            AppsFrame.Resize(6, 800, 600) to "220000000800000006" + "03200258",
            AppsFrame.Launch("ab") to "23000000026162",
            AppsFrame.Notice("E x") to "2400000003452078",
            AppsFrame.Shape(8, listOf(AppsRect(960, 68, 449, 463))) to "250000000c00000008" + "03c0004401c101cf",
            AppsFrame.Shape(8, emptyList()) to "250000000400000008",
            AppsFrame.Action(9, AppsCodec.ACTION_MAXIMIZE) to "26000000050000000903",
            AppsFrame.Size(1, 800, 600, 0, 28, 800, 572, scale = 315) to "1b00000012000000010320025800000" + "01c0320023c013b",
            AppsFrame.Ready(4, AppsCodec.READY_CLIPBOARD) to "27000000020401",
            AppsFrame.ClipOffer() to "2800000000",
            AppsFrame.ClipGet() to "2900000000",
            AppsFrame.ClipText("ñ") to "2a00000002c3b1",
            AppsFrame.Screen(9, 412, 900, 315) to "2b0000000a00000009019c0384013b",
            AppsFrame.Hide(2560, 1440, shown = true, apps = listOf("a", "b")) to "2c000000080a0005a001610a62",
            AppsFrame.Shown(true) to "2d0000000101",
            AppsFrame.ClipOffer(AppsCodec.CLIP_TEXT or AppsCodec.CLIP_IMAGE) to "280000000103",
            AppsFrame.ClipOffer(AppsCodec.CLIP_IMAGE, 7, 300_000) to "28000000090200000007000493e0",
            AppsFrame.ClipGet(AppsCodec.CLIP_IMAGE, 7, 262_144) to "29000000090200000007" + "00040000",
            AppsFrame.ClipData(7, 3, 1, byteArrayOf(8, 9)) to "2e0000000e0000000700000003000000010809",
            AppsFrame.ClipData(7, 0, 0, ByteArray(0)) to "2e0000000c000000070000000000000000",
        )
        for ((frame, wire) in golden) {
            assertEquals(wire, hex(AgentProtocol.encode(frame)), "encode $frame")
            assertEquals(listOf<AgentFrame>(frame), AgentProtocol.FrameDecoder().feed(unhex(wire)), "decode $wire")
        }
    }

    @Test
    fun window_numbers_use_all_32_bits() {
        val frame = AppsFrame.FrameEnd(0xFFFFFFFFL, 0x80000000L)
        assertEquals(listOf<AgentFrame>(frame), AgentProtocol.FrameDecoder().feed(AgentProtocol.encode(frame)))
    }

    @Test
    fun short_frames_are_rejected() {
        for (code in listOf(23, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 37, 38, 39, 43, 44)) {
            assertFailsWith<AgentProtocolException>("type $code") {
                AgentProtocol.FrameDecoder().feed(byteArrayOf(code.toByte(), 0, 0, 0, 1, 0))
            }
        }
        // An app id longer than the payload.
        val bad = AgentProtocol.encode(AppsFrame.Window(1, 0, 0, "abc", ""))
        val cut = bad.copyOf(bad.size - 1).also { it[4] = (it[4] - 1).toByte() }
        assertFailsWith<AgentProtocolException> { AgentProtocol.FrameDecoder().feed(cut) }
    }
}
