package io.github.danielperezmartinez.titanssh.ui

import io.github.danielperezmartinez.titanssh.terminal.DraggedOut
import io.github.danielperezmartinez.titanssh.terminal.DropCodec
import io.github.danielperezmartinez.titanssh.terminal.RemoteDrop
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull
import java.awt.Component
import java.awt.Point
import java.awt.datatransfer.DataFlavor
import java.awt.datatransfer.Transferable
import java.awt.datatransfer.UnsupportedFlavorException
import java.awt.dnd.DnDConstants
import java.awt.dnd.DragGestureEvent
import java.awt.dnd.DragGestureRecognizer
import java.awt.dnd.DragSource
import java.awt.dnd.DragSourceAdapter
import java.awt.dnd.DragSourceDropEvent
import java.awt.event.MouseEvent
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.nio.file.Files
import java.util.concurrent.TimeUnit

/**
 * Drags out of a remote window onto this computer (ADR-0039): when the mouse leaves the window
 * with its button held, the agent takes the drag from the host ([RemoteDrop.dragOut]) and this
 * starts one here with what it carried. The files come down at once to a folder of their own
 * under the temporary one, kept a day; an app that takes them before they are all here waits.
 */
internal class DesktopDragOut(private val drop: RemoteDrop, private val scope: CoroutineScope) {
    private var going = false

    /** The mouse left the window with the button held, at [event]: takes the drag, once per press. */
    fun left(event: MouseEvent) {
        if (going || !drop.enabled) return
        going = true
        scope.launch {
            try {
                val out = drop.dragOut() ?: return@launch
                val files = scope.async(Dispatchers.IO) { fetch(out) }
                // Back on the window's own thread (Compose's scope runs on AWT's).
                start(event, out, files)
            } finally {
                going = false
            }
        }
    }

    private suspend fun fetch(out: DraggedOut): Fetched? {
        try {
            val dir = newFolder() ?: return null
            val roots = mutableListOf<File>()
            var text: String? = null
            out.items.forEachIndexed { i, item ->
                when (item.kind) {
                    DropCodec.TEXT -> {
                        val bytes = java.io.ByteArrayOutputStream()
                        if (!drop.read(out, i) { bytes.write(it) }) return null
                        text = bytes.toString(Charsets.UTF_8)
                    }
                    DropCodec.FOLDER, DropCodec.FILE -> {
                        val target = File(dir, item.name).canonicalFile
                        // The names come from the host: nothing may land outside the folder.
                        if (!target.path.startsWith(dir.canonicalPath + File.separator)) return null
                        if ('/' !in item.name) roots += target
                        if (item.kind == DropCodec.FOLDER) {
                            target.mkdirs()
                        } else {
                            target.parentFile.mkdirs()
                            val ok = FileOutputStream(target).use { f -> drop.read(out, i) { f.write(it) } }
                            if (!ok) return null
                        }
                    }
                }
            }
            return Fetched(roots, text)
        } finally {
            drop.release(out)
        }
    }

    private fun start(event: MouseEvent, out: DraggedOut, files: Deferred<Fetched?>) {
        val component = event.component ?: return
        // AWT takes the drag's trigger from its recognizer: one of its own with this mouse event.
        val recognizer = Recognizer(component, event)
        val gesture = DragGestureEvent(recognizer, DnDConstants.ACTION_COPY, Point(event.x, event.y), listOf(event))
        val hasFiles = out.items.any { it.kind != DropCodec.TEXT }
        val hasText = out.items.any { it.kind == DropCodec.TEXT }
        runCatching {
            gesture.startDrag(DragSource.DefaultCopyDrop, DraggedTransferable(hasFiles, hasText, files), object : DragSourceAdapter() {
                override fun dragDropEnd(dsde: DragSourceDropEvent) = Unit
            })
        }
    }

    private companion object {
        val base = File(System.getProperty("java.io.tmpdir"), "titan-ssh-dragged")

        /** How long a drag's files are kept: the app that took them may read them later. */
        val keep = TimeUnit.DAYS.toMillis(1)

        fun newFolder(): File? = runCatching {
            base.mkdirs()
            base.listFiles()?.filter { System.currentTimeMillis() - it.lastModified() > keep }?.forEach { it.deleteRecursively() }
            Files.createTempDirectory(base.toPath(), "drag").toFile()
        }.getOrNull()
    }
}

/** Recognizes no gesture of its own: it carries [trigger] to start a drag already going. */
private class Recognizer(component: Component, trigger: MouseEvent) :
    DragGestureRecognizer(DragSource.getDefaultDragSource(), component, DnDConstants.ACTION_COPY) {
    init {
        appendEvent(trigger)
    }

    override fun registerListeners() = Unit
    override fun unregisterListeners() = Unit
}

/** What was dragged, here: the top files and folders, and the text. */
private class Fetched(val roots: List<File>, val text: String?)

/** The files and text of a drag out, waited for when an app asks for them. */
private class DraggedTransferable(
    private val hasFiles: Boolean,
    private val hasText: Boolean,
    private val fetched: Deferred<Fetched?>,
) : Transferable {
    private val uriList = DataFlavor("text/uri-list;class=java.lang.String")

    override fun getTransferDataFlavors(): Array<DataFlavor> = buildList {
        if (hasFiles) {
            add(DataFlavor.javaFileListFlavor)
            add(uriList)
        }
        if (hasText) add(DataFlavor.stringFlavor)
    }.toTypedArray()

    override fun isDataFlavorSupported(flavor: DataFlavor) = transferDataFlavors.any { it.equals(flavor) }

    override fun getTransferData(flavor: DataFlavor): Any {
        if (!isDataFlavorSupported(flavor)) throw UnsupportedFlavorException(flavor)
        val got = runBlocking { withTimeoutOrNull(WAIT) { fetched.await() } }
            ?: throw IOException("what was dragged did not come down")
        return when {
            flavor.equals(DataFlavor.javaFileListFlavor) -> got.roots
            flavor.equals(uriList) -> got.roots.joinToString("\r\n", postfix = "\r\n") { it.toPath().toUri().toString() }
            else -> got.text ?: throw IOException("no text")
        }
    }

    private companion object {
        /** How long a drop here waits for the files to come down. */
        const val WAIT = 10 * 60_000L
    }
}
