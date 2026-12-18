package io.github.danielperezmartinez.titanssh.terminal

import io.github.danielperezmartinez.titanssh.sftp.UploadReader
import io.github.danielperezmartinez.titanssh.sftp.UploadSource
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.withContext
import kotlin.time.TimeMark
import kotlin.time.TimeSource

/** Something dropped on this device, as the platform's drop gives it (ADR-0039). */
sealed interface Dropped {
    class Text(val text: String) : Dropped

    /** A file: [path] is its name inside what was dropped, '/' between folders. */
    class File(val path: String, val source: UploadSource) : Dropped

    /** A folder, even an empty one; its files come as [File]s under its [path]. */
    class Folder(val path: String) : Dropped
}

/** A drop on its way to the host: [sent] of [total] bytes. */
data class DropProgress(val id: Long, val sent: Long, val total: Long)

/**
 * A remote apps or desktop session's side of drag and drop (ADR-0039): [drop] tells the agent what
 * was dropped where, and the agent asks for each item piece by piece (`APPS_DROP_GET`), as the
 * clipboard's images; the pieces are as long as the link takes in well under a second, so the input
 * never waits long behind them. The agent lets it go on the host and says how it ended. One drop
 * at a time. Nothing here logs the content or the names.
 */
class RemoteDrop(
    private val send: (AgentFrame) -> Unit,
    private val notify: (String) -> Unit = {},
    private val io: CoroutineDispatcher = Dispatchers.IO,
    private val clock: TimeSource = TimeSource.Monotonic,
) {
    private sealed interface Event {
        data object Connecting : Event
        class Start(val window: Long, val x: Int, val y: Int, val items: List<Dropped>) : Event
        data object Cancel : Event
        class Frame(val frame: DropFrame) : Event
    }

    private val events = Channel<Event>(Channel.UNLIMITED)
    private val _progress = MutableStateFlow<DropProgress?>(null)

    /** The drop on its way, null when there is none. */
    val progress: StateFlow<DropProgress?> = _progress.asStateFlow()

    /** Whether the agent takes drops now ([ready] said so). */
    @kotlin.concurrent.Volatile
    var enabled = false
        private set

    // The state below is [run]'s only.
    private var nextId = 1L
    private var current: Transfer? = null

    private class Transfer(val id: Long, val items: List<Dropped>, val total: Long) {
        var sent = 0L
        var reader: UploadReader? = null
        var readerItem = -1
        var readerAt = 0L
        var piece = 0
        var asked: TimeMark? = null
    }

    /** The agent answered the hello: [flags] are `APPS_READY`'s. */
    fun ready(flags: Int) {
        enabled = flags and AppsCodec.READY_DROP != 0
    }

    /** Drops [items] at [x], [y] of [window]'s frame (0: the remote desktop's); false if it cannot go. */
    fun drop(window: Long, x: Int, y: Int, items: List<Dropped>): Boolean {
        if (!enabled || items.isEmpty()) return false
        events.trySend(Event.Start(window, x, y, items))
        return true
    }

    /** Gives up the drop on its way. */
    fun cancel() {
        events.trySend(Event.Cancel)
    }

    internal fun connecting() {
        enabled = false
        events.trySend(Event.Connecting)
    }

    internal fun receive(frame: DropFrame) {
        events.trySend(Event.Frame(frame))
    }

    /** Serves the drops until cancelled. */
    suspend fun run() {
        try {
            for (e in events) withContext(io) { handle(e) }
        } finally {
            current?.let(::close)
        }
    }

    private fun handle(e: Event) {
        when (e) {
            Event.Connecting -> current?.let {
                close(it)
                current = null
                _progress.value = null
                notify("Se ha cortado la conexión mientras se soltaba: no ha llegado al destino.")
            }
            is Event.Start -> start(e)
            Event.Cancel -> current?.let {
                send(DropFrame.Cancel(it.id))
                close(it)
                current = null
                _progress.value = null
            }
            is Event.Frame -> when (val f = e.frame) {
                is DropFrame.Get -> give(f)
                is DropFrame.Done -> done(f)
                else -> Unit
            }
        }
    }

    private fun start(e: Event.Start) {
        if (current != null) {
            notify("Espera a que termine lo que se está soltando.")
            return
        }
        val items = e.items.map { item ->
            when (item) {
                is Dropped.Text -> DropItem(DropCodec.TEXT, item.text.encodeToByteArray().size.toLong())
                is Dropped.File -> DropItem(DropCodec.FILE, item.source.size ?: -1, item.path)
                is Dropped.Folder -> DropItem(DropCodec.FOLDER, 0, item.path)
            }
        }
        val texts = items.filter { it.kind == DropCodec.TEXT }
        when {
            items.any { it.size < 0 } -> return notify("No se puede soltar: no se sabe el tamaño de un archivo.")
            items.size > DropCodec.MAX_ITEMS -> return notify("Demasiados archivos para soltarlos de una vez (máximo ${DropCodec.MAX_ITEMS}).")
            items.sumOf { it.size } > DropCodec.MAX_DROP -> return notify("Lo soltado pasa de 1 GB: súbelo por SFTP.")
            texts.size > 1 || texts.any { it.size > AppsCodec.MAX_CLIP_TEXT } ->
                return notify("El texto soltado es demasiado largo (máximo 1 MB).")
        }
        val t = Transfer(nextId++, e.items, items.sumOf { it.size })
        current = t
        _progress.value = DropProgress(t.id, 0, t.total)
        send(DropFrame.Drop(t.id, e.window, e.x, e.y, items))
    }

    private fun give(f: DropFrame.Get) {
        val t = current?.takeIf { it.id == f.id }
        val item = t?.items?.getOrNull(f.item)
        if (t == null || item == null) {
            send(DropFrame.Data(f.id, f.item, f.at, ByteArray(0)))
            return
        }
        t.piece = pieceSize(t.piece, t.asked?.elapsedNow()?.inWholeMilliseconds ?: 0)
        t.asked = clock.markNow()
        val bytes = runCatching { read(t, item, f.item, f.at, t.piece) }.getOrNull()
        if (bytes == null || bytes.isEmpty()) {
            notify("No se ha podido leer lo que se soltaba.")
            send(DropFrame.Data(f.id, f.item, f.at, ByteArray(0)))
            close(t)
            current = null
            _progress.value = null
            return
        }
        send(DropFrame.Data(f.id, f.item, f.at, bytes))
        t.sent += bytes.size
        _progress.value = DropProgress(t.id, t.sent, t.total)
    }

    /** [max] bytes of [item] (the [index]th) from [at] on. */
    private fun read(t: Transfer, item: Dropped, index: Int, at: Long, max: Int): ByteArray = when (item) {
        is Dropped.Text -> {
            val b = item.text.encodeToByteArray()
            b.copyOfRange(at.toInt(), minOf(b.size, at.toInt() + max))
        }
        is Dropped.Folder -> ByteArray(0)
        is Dropped.File -> {
            if (t.readerItem != index || t.readerAt != at) {
                t.reader?.close()
                t.reader = item.source.open(at)
                t.readerItem = index
                t.readerAt = at
            }
            val buf = ByteArray(max)
            var n = 0
            while (n < max) {
                val chunk = ByteArray(max - n)
                val r = t.reader!!.read(chunk)
                if (r <= 0) break
                chunk.copyInto(buf, n, 0, r)
                n += r
            }
            t.readerAt += n
            buf.copyOf(n)
        }
    }

    private fun close(t: Transfer) {
        runCatching { t.reader?.close() }
        t.reader = null
    }

    private fun done(f: DropFrame.Done) {
        val t = current?.takeIf { it.id == f.id }
        if (t != null) {
            close(t)
            current = null
            _progress.value = null
        }
        when (f.result) {
            DropCodec.DONE, DropCodec.CANCELLED -> Unit
            DropCodec.REFUSED -> notify("La app del destino no acepta lo que se ha soltado ahí.")
            DropCodec.SAVED -> notify("Este destino no admite soltar en sus ventanas: está en ${f.detail}.")
            else -> notify(failure(f.detail))
        }
    }

    private fun failure(detail: String): String = when (detail.substringBefore(' ')) {
        "E_DROP_SIZE" -> "Lo soltado pasa de 1 GB: súbelo por SFTP."
        "E_DROP_TEXT" -> "Este destino no admite soltar texto."
        "E_DROP_BUSY" -> "Espera a que termine lo que se está soltando."
        "E_DROP_WRITE" -> "El destino no ha podido guardar lo soltado (¿disco lleno?)."
        else -> "No se ha podido soltar en el destino."
    }
}
