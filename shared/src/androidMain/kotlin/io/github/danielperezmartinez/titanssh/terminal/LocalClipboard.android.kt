package io.github.danielperezmartinez.titanssh.terminal

import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Context
import android.os.PersistableBundle
import io.github.danielperezmartinez.titanssh.config.AndroidConfigContext

/**
 * Android's clipboard. Only the app in front can read it, and reading what
 * another app copied tells the user so: [state] looks only at its description,
 * which does not.
 */
private class AndroidClipboard(private val context: Context) : LocalClipboard {
    private val manager = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager

    override fun state(): ClipState? {
        val d = manager.primaryClipDescription ?: return null
        if (!d.hasMimeType("text/*")) return null
        return ClipState(d.timestamp.toString(), d.extras?.getString(ORIGIN))
    }

    override fun read(): String? =
        manager.primaryClip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(context)?.toString()

    override fun write(text: String, origin: String) {
        val description = ClipDescription("titan-ssh", arrayOf(ClipDescription.MIMETYPE_TEXT_PLAIN))
        description.extras = PersistableBundle().apply { putString(ORIGIN, origin) }
        manager.setPrimaryClip(ClipData(description, ClipData.Item(text)))
    }

    private companion object {
        const val ORIGIN = "io.github.danielperezmartinez.titanssh.ORIGIN"
    }
}

actual fun createLocalClipboard(): LocalClipboard = AndroidClipboard(AndroidConfigContext.require())
