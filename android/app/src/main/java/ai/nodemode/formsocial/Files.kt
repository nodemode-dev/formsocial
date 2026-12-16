package ai.nodemode.formsocial

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import android.webkit.CookieManager
import org.json.JSONObject
import java.io.File
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.util.UUID

object Files {
    private const val MAX_BYTES = 512L * 1024 * 1024
    const val MAX_TOTAL = 1024L * 1024 * 1024
    const val MAX_FILES = 20

    private fun folder(context: Context): File = File(context.cacheDir, "incoming").apply { mkdirs() }

    fun clean(context: Context) {
        folder(context).listFiles()?.forEach { it.delete() }
    }

    fun displayName(context: Context, uri: Uri): String? = runCatching {
        context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor ->
            if (cursor.moveToFirst()) cursor.getString(0) else null
        }
    }.getOrNull() ?: uri.lastPathSegment?.substringAfterLast('/')

    fun incoming(context: Context, uri: Uri, room: Long): JSONObject? {
        val cap = minOf(MAX_BYTES, room)
        if (cap <= 0) return null
        val id = UUID.randomUUID().toString()
        val target = File(folder(context), id)
        val ok = runCatching {
            context.contentResolver.openInputStream(uri)?.use { input ->
                target.outputStream().use { out ->
                    val buffer = ByteArray(256 * 1024)
                    var total = 0L
                    while (true) {
                        val n = input.read(buffer)
                        if (n < 0) break
                        total += n
                        if (total > cap) return@use false
                        out.write(buffer, 0, n)
                    }
                    true
                }
            } ?: false
        }.getOrDefault(false)
        if (!ok) {
            target.delete()
            return null
        }
        val name = displayName(context, uri)?.replace(Regex("[\\\\/:*?\"<>|]"), "_")?.take(120)?.ifBlank { null } ?: "Shared file"
        val mime = context.contentResolver.getType(uri).orEmpty()
        return JSONObject().put("id", id).put("name", name).put("mime", mime).put("size", target.length())
    }

    fun take(context: Context, id: String): InputStream? {
        if (!Regex("^[0-9a-f-]{36}$").matches(id)) return null
        val file = File(folder(context), id)
        if (!file.isFile) return null
        val stream = file.inputStream()
        file.delete()
        return stream
    }

    fun download(context: Context, from: String, to: Uri): Boolean = runCatching {
        val connection = URL(from).openConnection() as HttpURLConnection
        connection.instanceFollowRedirects = false
        connection.connectTimeout = 15000
        connection.readTimeout = 300000
        CookieManager.getInstance().getCookie(from)?.let { connection.setRequestProperty("Cookie", it) }
        try {
            if (connection.responseCode !in 200..299) return false
            context.contentResolver.openOutputStream(to, "wt")?.use { out -> connection.inputStream.use { it.copyTo(out) } } != null
        } finally {
            connection.disconnect()
        }
    }.getOrDefault(false)

    fun writeText(context: Context, text: String, to: Uri): Boolean = runCatching {
        context.contentResolver.openOutputStream(to, "wt")?.use { it.write(text.toByteArray(Charsets.UTF_8)) } != null
    }.getOrDefault(false)
}
