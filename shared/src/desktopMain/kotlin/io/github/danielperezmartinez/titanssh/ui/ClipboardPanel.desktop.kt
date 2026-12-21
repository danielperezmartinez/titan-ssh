package io.github.danielperezmartinez.titanssh.ui

import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.toComposeImageBitmap
import java.awt.RenderingHints
import java.awt.image.BufferedImage
import java.io.ByteArrayInputStream
import javax.imageio.ImageIO

internal actual fun decodeThumbnail(png: ByteArray, maxSide: Int): ImageBitmap? = runCatching {
    val image = ImageIO.read(ByteArrayInputStream(png)) ?: return null
    val scale = minOf(1.0, maxSide.toDouble() / maxOf(image.width, image.height))
    val w = maxOf(1, (image.width * scale).toInt())
    val h = maxOf(1, (image.height * scale).toInt())
    val small = BufferedImage(w, h, BufferedImage.TYPE_INT_ARGB)
    val g = small.createGraphics()
    g.setRenderingHint(RenderingHints.KEY_INTERPOLATION, RenderingHints.VALUE_INTERPOLATION_BILINEAR)
    g.drawImage(image, 0, 0, w, h, null)
    g.dispose()
    small.toComposeImageBitmap()
}.getOrNull()
