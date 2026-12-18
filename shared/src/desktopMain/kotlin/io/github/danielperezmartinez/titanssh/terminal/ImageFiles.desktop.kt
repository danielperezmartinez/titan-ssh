package io.github.danielperezmartinez.titanssh.terminal

import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import javax.imageio.ImageIO

actual fun imageAsPng(bytes: ByteArray): ClipImage = try {
    convert(bytes)
} catch (_: Exception) {
    ClipImage.None
}

private fun convert(bytes: ByteArray): ClipImage {
    val (width, height) = ImageIO.createImageInputStream(ByteArrayInputStream(bytes))?.use { input ->
        val reader = ImageIO.getImageReaders(input).asSequence().firstOrNull() ?: return ClipImage.None
        try {
            reader.input = input
            reader.getWidth(0).toLong() to reader.getHeight(0).toLong()
        } finally {
            reader.dispose()
        }
    } ?: return ClipImage.None
    if (width <= 0 || height <= 0) return ClipImage.None
    if (width * height > MAX_CLIP_PIXELS) return ClipImage.TooBig
    if (pngSize(bytes) != null) return if (bytes.size > AppsCodec.MAX_CLIP_IMAGE) ClipImage.TooBig else ClipImage.Png(bytes)
    val image = ImageIO.read(ByteArrayInputStream(bytes))?.let(::plain) ?: return ClipImage.None
    val out = ByteArrayOutputStream()
    if (!ImageIO.write(image, "png", out)) return ClipImage.None
    return if (out.size() > AppsCodec.MAX_CLIP_IMAGE) ClipImage.TooBig else ClipImage.Png(out.toByteArray())
}
