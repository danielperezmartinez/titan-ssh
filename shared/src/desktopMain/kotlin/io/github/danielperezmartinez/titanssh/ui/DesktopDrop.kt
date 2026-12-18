package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.foundation.draganddrop.dragAndDropTarget
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.danielperezmartinez.titanssh.terminal.RemoteDrop
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.Modifier
import androidx.compose.ui.draganddrop.DragAndDropEvent
import androidx.compose.ui.draganddrop.DragAndDropTarget
import androidx.compose.ui.draganddrop.awtTransferable
import io.github.danielperezmartinez.titanssh.sftp.UploadReader
import io.github.danielperezmartinez.titanssh.sftp.UploadSource
import io.github.danielperezmartinez.titanssh.terminal.Dropped
import java.awt.datatransfer.DataFlavor
import java.awt.datatransfer.Transferable
import java.awt.image.BufferedImage
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.RandomAccessFile
import java.net.URI
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import javax.imageio.ImageIO
import kotlin.math.roundToInt

/**
 * Takes what is dropped here from another app (ADR-0039) and gives it to [onDrop] with the point
 * in this node's root, in pixels; [enabled] says whether it takes drops now.
 */
@OptIn(ExperimentalComposeUiApi::class)
@Composable
internal fun Modifier.droppable(enabled: () -> Boolean, onDrop: (x: Int, y: Int, items: List<Dropped>) -> Boolean): Modifier {
    val take by rememberUpdatedState(onDrop)
    val target = remember {
        object : DragAndDropTarget {
            override fun onDrop(event: DragAndDropEvent): Boolean {
                val items = runCatching { droppedFrom(event.awtTransferable) }.getOrDefault(emptyList())
                if (items.isEmpty()) return false
                // The point in the window's content, which this node fills, in pixels.
                val native = event.nativeEvent as? java.awt.dnd.DropTargetDropEvent ?: return false
                val scale = native.dropTargetContext.component.graphicsConfiguration?.defaultTransform?.scaleX ?: 1.0
                return take((native.location.x * scale).roundToInt(), (native.location.y * scale).roundToInt(), items)
            }
        }
    }
    return dragAndDropTarget(shouldStartDragAndDrop = { enabled() }, target = target)
}

/** While [drop] sends something dropped: how far it got, and a way to give it up. */
@Composable
internal fun DropProgressBar(drop: RemoteDrop, modifier: Modifier = Modifier) {
    val p by drop.progress.collectAsState()
    val now = p ?: return
    val percent = if (now.total > 0) (now.sent * 100 / now.total).toInt() else 100
    Row(
        modifier.background(Color(0xCC202020)).padding(horizontal = 10.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("Soltando en el destino… $percent %", color = Color.White, fontSize = 13.sp)
        Box(Modifier.padding(start = 12.dp).clickable { drop.cancel() }) {
            Text("Cancelar", color = Color(0xFFFFB74D), fontSize = 13.sp)
        }
    }
}

/**
 * What [t] carries, as the host should get it: its files (folders with all they hold), else an
 * image with no file (one dragged from a web page) as a PNG, else its text.
 */
internal fun droppedFrom(t: Transferable): List<Dropped> {
    files(t)?.takeIf { it.isNotEmpty() }?.let { return it.flatMap(::walk) }
    if (t.isDataFlavorSupported(DataFlavor.imageFlavor)) {
        val image = runCatching { t.getTransferData(DataFlavor.imageFlavor) as? java.awt.Image }.getOrNull()
        val png = image?.let(::toPng)
        if (png != null) {
            val name = "imagen-" + LocalDateTime.now().format(DateTimeFormatter.ofPattern("yyyyMMdd-HHmmss")) + ".png"
            return listOf(Dropped.File(name, BytesSource(name, png)))
        }
    }
    if (t.isDataFlavorSupported(DataFlavor.stringFlavor)) {
        val text = runCatching { t.getTransferData(DataFlavor.stringFlavor) as? String }.getOrNull()
        if (!text.isNullOrEmpty()) return listOf(Dropped.Text(text))
    }
    return emptyList()
}

/** The files of [t]: Java's file list, or a `text/uri-list` of `file:` URIs (some Linux apps give only that). */
private fun files(t: Transferable): List<File>? {
    if (t.isDataFlavorSupported(DataFlavor.javaFileListFlavor)) {
        @Suppress("UNCHECKED_CAST")
        return runCatching { t.getTransferData(DataFlavor.javaFileListFlavor) as List<File> }.getOrNull()
    }
    val uriList = t.transferDataFlavors.firstOrNull { it.mimeType.startsWith("text/uri-list") && it.representationClass == String::class.java }
        ?: return null
    val text = runCatching { t.getTransferData(uriList) as String }.getOrNull() ?: return null
    return text.lineSequence().map { it.trim() }.filter { it.startsWith("file:") }
        .mapNotNull { runCatching { File(URI(it)) }.getOrNull() }.toList().takeIf { it.isNotEmpty() }
}

/** [top] and, for a folder, everything in it, named from [top]'s own name. */
private fun walk(top: File): List<Dropped> {
    if (!top.isDirectory) return listOf(Dropped.File(top.name, FileSource(top)))
    val out = mutableListOf<Dropped>()
    top.walkTopDown().onEnter { !java.nio.file.Files.isSymbolicLink(it.toPath()) || it == top }.forEach { f ->
        val rel = top.name + f.path.removePrefix(top.path).replace(File.separatorChar, '/')
        when {
            f.isDirectory -> out += Dropped.Folder(rel)
            f.isFile -> out += Dropped.File(rel, FileSource(f))
        }
    }
    return out
}

private fun toPng(image: java.awt.Image): ByteArray? {
    val w = image.getWidth(null)
    val h = image.getHeight(null)
    if (w <= 0 || h <= 0) return null
    val buffered = image as? BufferedImage ?: BufferedImage(w, h, BufferedImage.TYPE_INT_ARGB).also {
        val g = it.createGraphics()
        g.drawImage(image, 0, 0, null)
        g.dispose()
    }
    return ByteArrayOutputStream().use { out -> if (ImageIO.write(buffered, "png", out)) out.toByteArray() else null }
}

private class FileSource(private val file: File) : UploadSource {
    override val name: String = file.name
    override val size: Long = file.length()

    override fun open(offset: Long): UploadReader {
        val raf = RandomAccessFile(file, "r").also { it.seek(offset) }
        return object : UploadReader {
            override fun read(buffer: ByteArray): Int = raf.read(buffer)
            override fun close() = raf.close()
        }
    }
}

private class BytesSource(override val name: String, private val bytes: ByteArray) : UploadSource {
    override val size: Long = bytes.size.toLong()

    override fun open(offset: Long): UploadReader {
        var at = offset.toInt()
        return object : UploadReader {
            override fun read(buffer: ByteArray): Int {
                if (at >= bytes.size) return -1
                val n = minOf(buffer.size, bytes.size - at)
                bytes.copyInto(buffer, 0, at, at + n)
                at += n
                return n
            }

            override fun close() = Unit
        }
    }
}
