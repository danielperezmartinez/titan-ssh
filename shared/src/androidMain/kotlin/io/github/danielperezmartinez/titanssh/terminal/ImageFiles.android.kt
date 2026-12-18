package io.github.danielperezmartinez.titanssh.terminal

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import java.io.ByteArrayOutputStream

actual fun imageAsPng(bytes: ByteArray): ClipImage = try {
    convert(bytes)
} catch (_: Exception) {
    ClipImage.None
} catch (_: OutOfMemoryError) {
    ClipImage.TooBig
}

private fun convert(bytes: ByteArray): ClipImage {
    val size = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, size)
    if (size.outWidth <= 0 || size.outHeight <= 0) return ClipImage.None
    if (size.outWidth.toLong() * size.outHeight > MAX_CLIP_PIXELS) return ClipImage.TooBig
    if (size.outMimeType == "image/png") {
        return if (bytes.size > AppsCodec.MAX_CLIP_IMAGE) ClipImage.TooBig else ClipImage.Png(bytes)
    }
    val bitmap = BitmapFactory.decodeByteArray(bytes, 0, bytes.size) ?: return ClipImage.None
    val out = ByteArrayOutputStream()
    bitmap.compress(Bitmap.CompressFormat.PNG, 100, out)
    bitmap.recycle()
    return if (out.size() > AppsCodec.MAX_CLIP_IMAGE) ClipImage.TooBig else ClipImage.Png(out.toByteArray())
}
