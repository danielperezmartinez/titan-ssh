package io.github.danielperezmartinez.titanssh.terminal

import java.awt.Image
import java.awt.Toolkit
import java.awt.datatransfer.Clipboard
import java.awt.datatransfer.DataFlavor
import java.awt.datatransfer.StringSelection
import java.awt.datatransfer.Transferable
import java.awt.datatransfer.UnsupportedFlavorException
import java.awt.image.BufferedImage
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.security.MessageDigest
import javax.imageio.ImageIO

/**
 * The desktop's clipboard. The system does not number the copies: the content itself is the stamp.
 * One image file copied in a file manager counts as that image ([imageFile]).
 */
private object DesktopClipboard : LocalClipboard {
    /** The last copy a session wrote (its digest) and which one. */
    @Volatile
    private var written: ClipState? = null

    override fun state(): ClipState? {
        // Of a text with an image (a table, say) the text is enough to tell one copy from the next.
        val text = read()
        val pixels = has(DataFlavor.imageFlavor)
        val file = if (pixels) null else copiedImageFile()
        val stamp = when {
            text != null -> digest(text)
            pixels -> digest(readPixels() ?: return null)
            file != null -> digest("file:${file.absolutePath}:${file.length()}:${file.lastModified()}")
            else -> return null
        }
        val image = pixels || file != null
        val kinds = (if (text != null) AppsCodec.CLIP_TEXT else 0) or (if (image) AppsCodec.CLIP_IMAGE else 0)
        return ClipState(stamp, written?.takeIf { it.stamp == stamp }?.origin, kinds)
    }

    override fun read(): String? = patiently {
        if (!it.isDataFlavorAvailable(DataFlavor.stringFlavor)) return@patiently null
        (it.getData(DataFlavor.stringFlavor) as? String)?.takeIf { text -> text.isNotEmpty() }
    }

    override fun readImage(): ClipImage {
        val image = readPixels() ?: return copiedImageFile()?.let(::fileImage) ?: ClipImage.None
        if (image.width.toLong() * image.height > MAX_CLIP_PIXELS) return ClipImage.TooBig
        val out = ByteArrayOutputStream()
        if (!ImageIO.write(image, "png", out)) return ClipImage.None
        return if (out.size() > AppsCodec.MAX_CLIP_IMAGE) ClipImage.TooBig else ClipImage.Png(out.toByteArray())
    }

    override fun write(text: String, origin: String) {
        written = ClipState(digest(text), origin)
        patiently { it.setContents(StringSelection(text), null) }
    }

    override fun writeImage(png: ByteArray, origin: String): Boolean {
        val image = ImageIO.read(ByteArrayInputStream(png))?.let(::plain) ?: return false
        written = ClipState(digest(image), origin)
        patiently { it.setContents(ImageSelection(image), null) }
        return true
    }

    private fun has(flavor: DataFlavor): Boolean = patiently { it.isDataFlavorAvailable(flavor) }

    /** The image file copied in a file manager, when it is one alone. */
    private fun copiedImageFile(): File? = patiently {
        if (!it.isDataFlavorAvailable(DataFlavor.javaFileListFlavor)) return@patiently null
        (it.getData(DataFlavor.javaFileListFlavor) as? List<*>)?.let(::imageFile)
    }

    private fun readPixels(): BufferedImage? = patiently {
        if (!it.isDataFlavorAvailable(DataFlavor.imageFlavor)) return@patiently null
        (it.getData(DataFlavor.imageFlavor) as? Image)?.let(::plain)
    }

    private fun digest(text: String): String = hex(MessageDigest.getInstance("SHA-256").digest(text.encodeToByteArray()))

    private fun digest(image: BufferedImage): String {
        val md = MessageDigest.getInstance("SHA-256")
        md.update("${image.width}x${image.height}".encodeToByteArray())
        val row = IntArray(image.width)
        val bytes = ByteArray(image.width * 3)
        for (y in 0 until image.height) {
            image.getRGB(0, y, image.width, 1, row, 0, image.width)
            // Not the transparency: some systems lose it on the way.
            for (x in row.indices) {
                bytes[3 * x] = (row[x] shr 16).toByte()
                bytes[3 * x + 1] = (row[x] shr 8).toByte()
                bytes[3 * x + 2] = row[x].toByte()
            }
            md.update(bytes)
        }
        return hex(md.digest())
    }

    private fun hex(b: ByteArray) = b.joinToString("") { "%02x".format(it) }

    /** On Windows the clipboard is one app's at a time, and busy for a moment now and then. */
    private fun <T> patiently(block: (Clipboard) -> T): T {
        val clipboard = Toolkit.getDefaultToolkit().systemClipboard
        repeat(BUSY_RETRIES) {
            try {
                return block(clipboard)
            } catch (_: IllegalStateException) {
                Thread.sleep(BUSY_MILLIS)
            }
        }
        return block(clipboard)
    }

    private const val BUSY_RETRIES = 5
    private const val BUSY_MILLIS = 20L
}

/**
 * [image] as RGB, or ARGB if any of it is transparent: with a transparency
 * nobody uses, the apps that know none paint it black.
 */
internal fun plain(image: Image): BufferedImage? {
    val width = image.getWidth(null)
    val height = image.getHeight(null)
    if (width <= 0 || height <= 0) return null
    val clear = image is BufferedImage && image.colorModel.hasAlpha() && run {
        val row = IntArray(width)
        (0 until height).any { y ->
            image.getRGB(0, y, width, 1, row, 0, width)
            row.any { it ushr 24 != 0xFF }
        }
    }
    val type = if (clear) BufferedImage.TYPE_INT_ARGB else BufferedImage.TYPE_INT_RGB
    if (image is BufferedImage && image.type == type) return image
    return BufferedImage(width, height, type).also {
        val g = it.createGraphics()
        g.drawImage(image, 0, 0, null)
        g.dispose()
    }
}

/** The image file of [files], if they are one alone of a format the clipboard can carry. */
internal fun imageFile(files: List<*>): File? {
    val file = files.singleOrNull() as? File ?: return null
    return file.takeIf { it.extension.lowercase() in IMAGE_FILES && it.isFile }
}

private val IMAGE_FILES = setOf("png", "jpg", "jpeg", "gif", "bmp")

/** The image in [file], as a PNG: a PNG as it is, any other decoded once its size is known to fit. */
internal fun fileImage(file: File): ClipImage = try {
    readFileImage(file)
} catch (_: Exception) {
    ClipImage.None
}

private fun readFileImage(file: File): ClipImage {
    if (file.length() > AppsCodec.MAX_CLIP_IMAGE && file.extension.equals("png", ignoreCase = true)) return ClipImage.TooBig
    val (width, height) = ImageIO.createImageInputStream(file)?.use { input ->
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
    val bytes = file.readBytes()
    if (pngSize(bytes) != null) return ClipImage.Png(bytes)
    val image = ImageIO.read(ByteArrayInputStream(bytes))?.let(::plain) ?: return ClipImage.None
    val out = ByteArrayOutputStream()
    if (!ImageIO.write(image, "png", out)) return ClipImage.None
    return if (out.size() > AppsCodec.MAX_CLIP_IMAGE) ClipImage.TooBig else ClipImage.Png(out.toByteArray())
}

private class ImageSelection(private val image: BufferedImage) : Transferable {
    override fun getTransferDataFlavors() = arrayOf(DataFlavor.imageFlavor)
    override fun isDataFlavorSupported(flavor: DataFlavor) = flavor == DataFlavor.imageFlavor
    override fun getTransferData(flavor: DataFlavor): Any =
        if (isDataFlavorSupported(flavor)) image else throw UnsupportedFlavorException(flavor)
}

actual fun createLocalClipboard(): LocalClipboard = DesktopClipboard
