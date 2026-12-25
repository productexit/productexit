package com.productexit.app.feature.listing

import java.text.NumberFormat
import java.util.Locale

private val types = mapOf(
    "pdf" to "application/pdf", "png" to "image/png", "jpg" to "image/jpeg", "gif" to "image/gif", "webp" to "image/webp",
    "zip" to "application/zip", "csv" to "text/csv", "txt" to "text/plain", "md" to "text/markdown", "json" to "application/json",
    "doc" to "application/msword", "xls" to "application/vnd.ms-excel", "ppt" to "application/vnd.ms-powerpoint",
    "docx" to "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
    "xlsx" to "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    "pptx" to "application/vnd.openxmlformats-officedocument.presentationml.presentation",
)

/** The name with an extension, which viewers go by: what the server said the file is, or else its first bytes. */
fun fileName(name: String, mime: String, bytes: ByteArray): String {
    if (Regex(".+\\.[A-Za-z0-9]{1,8}").matches(name.trim())) return name
    val extension = types.entries.firstOrNull { it.value == mime.lowercase() }?.key ?: sniffed(bytes)
    return if (extension == null) name else "${name.trim().ifEmpty { "file" }}.$extension"
}

/** What a viewer is asked to open it as: the server's word, unless that says nothing. */
fun contentType(name: String, mime: String, bytes: ByteArray): String {
    val said = mime.lowercase()
    if ('/' in said && said != "application/octet-stream") return said
    val extension = name.substringAfterLast('.', "").lowercase().let { if (it == "jpeg") "jpg" else it }
    return types[sniffed(bytes)?.takeIf { it != "zip" } ?: extension] ?: "application/octet-stream"
}

private fun sniffed(bytes: ByteArray): String? {
    fun starts(vararg head: Int) = bytes.size >= head.size && head.indices.all { bytes[it] == head[it].toByte() }
    return when {
        starts(0x25, 0x50, 0x44, 0x46) -> "pdf"
        starts(0x89, 0x50, 0x4E, 0x47) -> "png"
        starts(0xFF, 0xD8, 0xFF) -> "jpg"
        starts(0x47, 0x49, 0x46, 0x38) -> "gif"
        starts(0x50, 0x4B, 0x03, 0x04) -> "zip"
        else -> null
    }
}

/** "48 KB", "1.2 MB". */
fun sizeText(bytes: Long, locale: Locale = Locale.getDefault()): String {
    val number = NumberFormat.getNumberInstance(locale).apply { maximumFractionDigits = 1 }
    return when {
        bytes < 1_000 -> if (bytes == 1L) "1 byte" else "$bytes bytes"
        bytes < 999_500 -> "${Math.round(bytes / 1_000.0)} KB"
        else -> "${number.format(bytes / 1_000_000.0)} MB"
    }
}
