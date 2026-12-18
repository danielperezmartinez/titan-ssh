package io.github.danielperezmartinez.titanssh.terminal

import java.awt.image.BufferedImage
import java.io.ByteArrayOutputStream
import java.io.File
import java.nio.file.Files
import java.util.zip.CRC32
import javax.imageio.ImageIO
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertNull

/** An image file copied in a file manager goes as that image (ADR-0038). */
class ClipboardImageFileTest {
    private val dir = Files.createTempDirectory("clip-file").toFile()

    @AfterTest
    fun cleanUp() {
        dir.deleteRecursively()
    }

    private fun picture(): BufferedImage = BufferedImage(40, 30, BufferedImage.TYPE_INT_RGB).also {
        for (x in 0 until 40) for (y in 0 until 30) it.setRGB(x, y, (x * 6 shl 16) or (y * 8 shl 8) or 0x40)
    }

    private fun save(name: String, format: String): File =
        File(dir, name).also { ImageIO.write(picture(), format, it) }

    @Test
    fun onlyOneImageFileCounts() {
        val png = save("a.png", "png")
        val jpg = save("b.JPG", "jpg")
        val text = File(dir, "c.txt").apply { writeText("hi") }
        assertEquals(png, imageFile(listOf(png)))
        assertEquals(jpg, imageFile(listOf(jpg)))
        assertNull(imageFile(listOf(png, jpg)), "two files are no image")
        assertNull(imageFile(listOf(text)))
        assertNull(imageFile(listOf(File(dir, "gone.png"))))
        assertNull(imageFile(listOf(dir)))
        assertNull(imageFile(emptyList<File>()))
    }

    @Test
    fun aPngGoesAsItIs() {
        val png = save("a.png", "png")
        val image = assertIs<ClipImage.Png>(fileImage(png))
        assertContentEquals(png.readBytes(), image.bytes)
    }

    @Test
    fun anotherFormatBecomesAPng() {
        val bmp = save("a.bmp", "bmp")
        val image = assertIs<ClipImage.Png>(fileImage(bmp))
        assertEquals(40L to 30L, pngSize(image.bytes))
        val back = ImageIO.read(image.bytes.inputStream())
        assertEquals(picture().getRGB(17, 11), back.getRGB(17, 11))
    }

    @Test
    fun tooManyPixelsIsNotDecoded() {
        // Only the header: a reader that decoded it would fail, not say it is too big.
        val big = File(dir, "big.png").apply { writeBytes(pngHeaderOnly(10_000, 10_000)) }
        assertEquals(ClipImage.TooBig, fileImage(big))
    }

    @Test
    fun notAnImageIsNone() {
        val fake = File(dir, "fake.png").apply { writeText("not a picture") }
        assertEquals(ClipImage.None, fileImage(fake))
    }

    private fun pngHeaderOnly(width: Int, height: Int): ByteArray {
        val out = ByteArrayOutputStream()
        out.write(byteArrayOf(0x89.toByte(), 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A))
        val ihdr = ByteArrayOutputStream().apply {
            write("IHDR".toByteArray())
            for (n in listOf(width, height)) write(byteArrayOf((n ushr 24).toByte(), (n ushr 16).toByte(), (n ushr 8).toByte(), n.toByte()))
            write(byteArrayOf(8, 2, 0, 0, 0))
        }.toByteArray()
        out.write(byteArrayOf(0, 0, 0, 13))
        out.write(ihdr)
        val crc = CRC32().apply { update(ihdr) }.value
        out.write(byteArrayOf((crc ushr 24).toByte(), (crc ushr 16).toByte(), (crc ushr 8).toByte(), crc.toByte()))
        return out.toByteArray()
    }
}
