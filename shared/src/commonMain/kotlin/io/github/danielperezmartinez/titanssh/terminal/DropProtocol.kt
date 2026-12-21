package io.github.danielperezmartinez.titanssh.terminal

/**
 * The drag and drop frames (ADR-0039; `agent/internal/protocol/drop.go` has the layout): what the
 * client drops on a remote window or desktop goes up in pieces the agent asks for, one at a time.
 */
object DropCodec {
    const val TEXT = 1
    const val FILE = 2
    const val FOLDER = 3

    /** `APPS_DROP_DONE` results. */
    const val DONE = 0
    const val REFUSED = 1
    const val SAVED = 2
    const val FAILED = 3
    const val CANCELLED = 4

    /** The most one drop carries, all its items together. */
    const val MAX_DROP = 1L shl 30
    const val MAX_ITEMS = 4096

    /** Set in the ids of drags out of a remote window, which the client numbers. */
    const val DRAG_OUT_ID = 1L shl 31

    internal fun decode(type: AgentProtocol.Type, p: ByteArray): AgentFrame {
        val need = when (type) {
            AgentProtocol.Type.APPS_DROP, AgentProtocol.Type.APPS_DRAG_OFFER,
            AgentProtocol.Type.APPS_DROP_GET, AgentProtocol.Type.APPS_DROP_DATA -> 14
            AgentProtocol.Type.APPS_DROP_DONE -> 5
            else -> 4
        }
        if (p.size < need) throw AgentProtocolException("Short ${type.name} frame: ${p.size} bytes")
        val id = u32(p, 0)
        return when (type) {
            AgentProtocol.Type.APPS_DROP, AgentProtocol.Type.APPS_DRAG_OFFER -> {
                val n = u16(p, 12)
                var at = 14
                val items = List(n) {
                    if (p.size < at + 11) throw AgentProtocolException("Short APPS_DROP item")
                    val len = u16(p, at + 9)
                    if (p.size < at + 11 + len) throw AgentProtocolException("Short APPS_DROP name")
                    DropItem(p[at].toInt() and 0xFF, u64(p, at + 1), p.copyOfRange(at + 11, at + 11 + len).decodeToString())
                        .also { at += 11 + len }
                }
                if (type == AgentProtocol.Type.APPS_DRAG_OFFER) DropFrame.Offer(id, items)
                else DropFrame.Drop(id, u32(p, 4), u16(p, 8), u16(p, 10), items)
            }
            AgentProtocol.Type.APPS_DROP_GET -> DropFrame.Get(id, u16(p, 4), u64(p, 6))
            AgentProtocol.Type.APPS_DROP_DATA -> DropFrame.Data(id, u16(p, 4), u64(p, 6), p.copyOfRange(14, p.size))
            AgentProtocol.Type.APPS_DROP_DONE -> DropFrame.Done(id, p[4].toInt() and 0xFF, p.copyOfRange(5, p.size).decodeToString())
            AgentProtocol.Type.APPS_DROP_CANCEL -> DropFrame.Cancel(id)
            AgentProtocol.Type.APPS_DRAG_OUT -> DropFrame.DragOut(id)
            else -> throw AgentProtocolException("Not a drop frame: ${type.name}")
        }
    }

    internal fun payload(f: DropFrame): ByteArray = when (f) {
        is DropFrame.Offer -> payload(DropFrame.Drop(f.id, 0, 0, 0, f.items))
        is DropFrame.DragOut -> ByteArray(4).also { putU32(it, 0, f.id) }
        is DropFrame.Drop -> {
            val names = f.items.map { it.name.encodeToByteArray() }
            val out = ByteArray(14 + names.sumOf { 11 + it.size })
            putU32(out, 0, f.id); putU32(out, 4, f.window); putU16(out, 8, f.x); putU16(out, 10, f.y)
            putU16(out, 12, f.items.size)
            var at = 14
            f.items.forEachIndexed { i, it ->
                out[at] = it.kind.toByte()
                putU64(out, at + 1, it.size)
                putU16(out, at + 9, names[i].size)
                names[i].copyInto(out, at + 11)
                at += 11 + names[i].size
            }
            out
        }
        is DropFrame.Get -> ByteArray(14).also { putU32(it, 0, f.id); putU16(it, 4, f.item); putU64(it, 6, f.at) }
        is DropFrame.Data -> ByteArray(14 + f.bytes.size).also {
            putU32(it, 0, f.id); putU16(it, 4, f.item); putU64(it, 6, f.at); f.bytes.copyInto(it, 14)
        }
        is DropFrame.Done -> ByteArray(5).also { putU32(it, 0, f.id); it[4] = f.result.toByte() } + f.detail.encodeToByteArray()
        is DropFrame.Cancel -> ByteArray(4).also { putU32(it, 0, f.id) }
    }

    private fun u16(b: ByteArray, at: Int): Int = ((b[at].toInt() and 0xFF) shl 8) or (b[at + 1].toInt() and 0xFF)
    private fun u32(b: ByteArray, at: Int): Long = (0 until 4).fold(0L) { n, i -> (n shl 8) or (b[at + i].toLong() and 0xFF) }
    private fun u64(b: ByteArray, at: Int): Long = (0 until 8).fold(0L) { n, i -> (n shl 8) or (b[at + i].toLong() and 0xFF) }
    private fun putU16(b: ByteArray, at: Int, v: Int) {
        b[at] = (v shr 8).toByte(); b[at + 1] = v.toByte()
    }
    private fun putU32(b: ByteArray, at: Int, v: Long) {
        for (i in 0 until 4) b[at + i] = (v shr (8 * (3 - i))).toByte()
    }
    private fun putU64(b: ByteArray, at: Int, v: Long) {
        for (i in 0 until 8) b[at + i] = (v shr (8 * (7 - i))).toByte()
    }
}

/** One thing dropped: [kind] is `DropCodec.TEXT`, `FILE` or `FOLDER`; [name] its path, '/' between folders. */
data class DropItem(val kind: Int, val size: Long, val name: String = "")

/** The drag and drop frames (see [DropCodec]). */
sealed interface DropFrame : AgentFrame {
    /** Client → agent: [items] dropped at [x], [y] of [window]'s frame (0: of the remote desktop). */
    data class Drop(val id: Long, val window: Long, val x: Int, val y: Int, val items: List<DropItem>) : DropFrame {
        override val type get() = AgentProtocol.Type.APPS_DROP
    }

    /** Agent → client: the piece of [item] from [at] on. */
    data class Get(val id: Long, val item: Int, val at: Long) : DropFrame {
        override val type get() = AgentProtocol.Type.APPS_DROP_GET
    }

    /** Client → agent: the answer to [Get]; empty when it cannot be given. */
    class Data(val id: Long, val item: Int, val at: Long, val bytes: ByteArray) : DropFrame {
        override val type get() = AgentProtocol.Type.APPS_DROP_DATA
        override fun equals(other: Any?) =
            other is Data && id == other.id && item == other.item && at == other.at && bytes.contentEquals(other.bytes)
        override fun hashCode() = 31 * id.hashCode() + at.hashCode()

        // Never the content.
        override fun toString() = "Data(id=$id, item=$item, at=$at, ${bytes.size} bytes)"
    }

    /** Agent → client: how it ended (`DropCodec.DONE`…); [detail] is the folder of `SAVED`, the reason of `FAILED`. */
    data class Done(val id: Long, val result: Int, val detail: String = "") : DropFrame {
        override val type get() = AgentProtocol.Type.APPS_DROP_DONE
    }

    /** Client → agent: a drag that began in a window left it with the button held; [id] has `DRAG_OUT_ID`. */
    data class DragOut(val id: Long) : DropFrame {
        override val type get() = AgentProtocol.Type.APPS_DRAG_OUT
    }

    /** Agent → client: what the drag out [id] carries, read with [Get] and [Data]; none when nothing was dragged. */
    data class Offer(val id: Long, val items: List<DropItem>) : DropFrame {
        override val type get() = AgentProtocol.Type.APPS_DRAG_OFFER
    }

    /** Client → agent: the user gave it up (or, for a drag out, the client read all it wanted). */
    data class Cancel(val id: Long) : DropFrame {
        override val type get() = AgentProtocol.Type.APPS_DROP_CANCEL
    }
}
