package io.github.danielperezmartinez.titanssh.terminal

import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.PersistableBundle
import io.github.danielperezmartinez.titanssh.config.AndroidConfigContext
import java.io.ByteArrayOutputStream

/**
 * Android's clipboard. Only the app in front can read it, and reading what
 * another app copied tells the user so: [state] looks only at its description,
 * which does not. Images go as the address of a content provider, ours for
 * those that come from a host ([ClipboardImageProvider]).
 */
private class AndroidClipboard(private val context: Context) : LocalClipboard {
    private val manager = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager

    override fun state(): ClipState? {
        val d = manager.primaryClipDescription ?: return null
        val kinds = clipKinds((0 until d.mimeTypeCount).map(d::getMimeType))
        if (kinds == 0) return null
        return ClipState(d.timestamp.toString(), d.extras?.getString(ORIGIN), kinds)
    }

    override fun read(): String? = item()?.coerceToText(context)?.toString()

    override fun readImage(): ClipImage {
        val uri = item()?.uri ?: return ClipImage.None
        fun open() = context.contentResolver.openInputStream(uri)
        val size = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        open()?.use { BitmapFactory.decodeStream(it, null, size) }
        if (size.outWidth <= 0 || size.outHeight <= 0) return ClipImage.None
        if (size.outWidth.toLong() * size.outHeight > MAX_CLIP_PIXELS) return ClipImage.TooBig
        if (size.outMimeType == PNG) {
            val bytes = open()?.use { it.readAtMost(AppsCodec.MAX_CLIP_IMAGE + 1) } ?: return ClipImage.None
            return if (bytes.size > AppsCodec.MAX_CLIP_IMAGE) ClipImage.TooBig else ClipImage.Png(bytes)
        }
        val bitmap = open()?.use { BitmapFactory.decodeStream(it) } ?: return ClipImage.None
        val out = ByteArrayOutputStream()
        bitmap.compress(Bitmap.CompressFormat.PNG, 100, out)
        bitmap.recycle()
        return if (out.size() > AppsCodec.MAX_CLIP_IMAGE) ClipImage.TooBig else ClipImage.Png(out.toByteArray())
    }

    override fun write(text: String, origin: String) =
        put(ClipDescription.MIMETYPE_TEXT_PLAIN, ClipData.Item(text), origin)

    override fun writeImage(png: ByteArray, origin: String): Boolean {
        put(PNG, ClipData.Item(ClipboardImageProvider.save(context, png)), origin)
        return true
    }

    private fun item(): ClipData.Item? = manager.primaryClip?.takeIf { it.itemCount > 0 }?.getItemAt(0)

    private fun put(type: String, item: ClipData.Item, origin: String) {
        val description = ClipDescription("titan-ssh", arrayOf(type))
        description.extras = PersistableBundle().apply { putString(ORIGIN, origin) }
        manager.setPrimaryClip(ClipData(description, item))
    }

    private companion object {
        const val ORIGIN = "io.github.danielperezmartinez.titanssh.ORIGIN"
        const val PNG = "image/png"
    }
}

/** The `AppsCodec.CLIP_*` bits of a copy of these MIME types. The address an image comes with is no text. */
internal fun clipKinds(types: List<String>): Int {
    val image = types.any { it.startsWith("image/") }
    val text = types.any { it.startsWith("text/") && !(image && it == ClipDescription.MIMETYPE_TEXT_URILIST) }
    return (if (text) AppsCodec.CLIP_TEXT else 0) or (if (image) AppsCodec.CLIP_IMAGE else 0)
}

private fun java.io.InputStream.readAtMost(limit: Int): ByteArray {
    val out = ByteArrayOutputStream()
    val buffer = ByteArray(64 * 1024)
    while (out.size() < limit) {
        val n = read(buffer, 0, minOf(buffer.size, limit - out.size()))
        if (n < 0) break
        out.write(buffer, 0, n)
    }
    return out.toByteArray()
}

actual fun createLocalClipboard(): LocalClipboard = AndroidClipboard(AndroidConfigContext.require())
