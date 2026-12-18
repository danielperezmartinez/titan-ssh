package io.github.danielperezmartinez.titanssh.terminal

/**
 * The image in the file [bytes] (PNG, JPEG, GIF, BMP…), as a PNG for the
 * clipboard: a PNG as it is, any other decoded once its size in the header is
 * known to fit [MAX_CLIP_PIXELS]. Blocks.
 */
expect fun imageAsPng(bytes: ByteArray): ClipImage
