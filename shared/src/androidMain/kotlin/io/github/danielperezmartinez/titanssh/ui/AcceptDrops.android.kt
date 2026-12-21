package io.github.danielperezmartinez.titanssh.ui

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import androidx.compose.foundation.draganddrop.dragAndDropTarget
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.draganddrop.DragAndDropEvent
import androidx.compose.ui.draganddrop.DragAndDropTarget
import androidx.compose.ui.draganddrop.mimeTypes
import androidx.compose.ui.draganddrop.toAndroidDragEvent
import androidx.compose.ui.platform.LocalContext
import io.github.danielperezmartinez.titanssh.sftp.ContentUploadSource
import io.github.danielperezmartinez.titanssh.terminal.Dropped
import kotlin.math.roundToInt

/**
 * Drops from another app in split screen or a floating window: its `ClipData` items, a content URI
 * as a file (read with the permission the drop grants) and text as text.
 */
@Composable
actual fun Modifier.acceptDrops(enabled: () -> Boolean, onDrop: (x: Int, y: Int, items: List<Dropped>) -> Boolean): Modifier {
    val context = LocalContext.current
    val take by rememberUpdatedState(onDrop)
    val target = remember(context) {
        object : DragAndDropTarget {
            override fun onDrop(event: DragAndDropEvent): Boolean {
                val e = event.toAndroidDragEvent()
                // Without it, another app's content URIs cannot be read; it lasts while the activity lives.
                context.findActivity()?.requestDragAndDropPermissions(e)
                val clip = e.clipData ?: return false
                val files = mutableListOf<Dropped>()
                val texts = mutableListOf<String>()
                for (i in 0 until clip.itemCount) {
                    val item = clip.getItemAt(i)
                    val uri = item.uri
                    if (uri != null) {
                        val source = ContentUploadSource(context.applicationContext, uri)
                        files += Dropped.File(source.name.replace('/', '_'), source)
                    } else {
                        item.text?.toString()?.takeIf { it.isNotEmpty() }?.let(texts::add)
                    }
                }
                val items = files + texts.takeIf { it.isNotEmpty() }?.let { listOf(Dropped.Text(it.joinToString("\n"))) }.orEmpty()
                if (items.isEmpty()) return false
                return take(e.x.roundToInt(), e.y.roundToInt(), items)
            }
        }
    }
    return dragAndDropTarget(shouldStartDragAndDrop = { enabled() && it.mimeTypes().isNotEmpty() }, target = target)
}

private tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}
