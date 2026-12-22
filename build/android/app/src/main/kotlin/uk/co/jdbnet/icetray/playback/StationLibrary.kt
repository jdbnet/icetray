package uk.co.jdbnet.icetray.playback

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File

internal data class Station(
    val id: String,
    val name: String,
    val url: String,
    val artworkPath: String?,
)

/** Reads the library that the Go app saves. It is never written from here. */
internal object StationLibrary {
    private const val PREFS = "playback"
    private const val LAST_STATION = "lastStationId"

    private fun directory(context: Context) = File(context.filesDir, "IceTray")

    private fun config(context: Context): JSONObject? {
        val main = File(directory(context), "config.json")
        val backup = File(directory(context), "config.json.bak")
        for (file in listOf(main, backup)) {
            val parsed = runCatching { JSONObject(file.readText()) }.getOrNull()
            if (parsed != null) return parsed
        }
        return null
    }

    fun stations(context: Context): List<Station> {
        val streams = config(context)?.optJSONArray("streams") ?: return emptyList()
        return (0 until streams.length()).mapNotNull { index ->
            val item = streams.optJSONObject(index) ?: return@mapNotNull null
            val id = item.optString("id")
            val url = item.optString("url")
            if (id.isBlank() || url.isBlank()) return@mapNotNull null
            val image = item.optString("image")
            val artwork = File(File(directory(context), "images"), image)
            Station(id, item.optString("name").ifBlank { url }, url, artwork.path.takeIf { image.isNotBlank() && artwork.isFile })
        }
    }

    fun crossfadeMs(context: Context): Int = (config(context)?.optInt("crossfade_seconds", 2) ?: 2) * 1000

    fun lastStationId(context: Context): String =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString(LAST_STATION, null)
            ?: config(context)?.optString("last_stream_id") ?: ""

    fun rememberStation(context: Context, id: String) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString(LAST_STATION, id).apply()
    }

    /** A small copy of the artwork: the car cannot read our files, so it is sent as bytes. */
    fun thumbnail(path: String): ByteArray? {
        val bitmap = BitmapFactory.decodeFile(path) ?: return null
        val scale = minOf(1f, 192f / maxOf(bitmap.width, bitmap.height))
        val small = Bitmap.createScaledBitmap(
            bitmap,
            (bitmap.width * scale).toInt().coerceAtLeast(1),
            (bitmap.height * scale).toInt().coerceAtLeast(1),
            true,
        )
        val out = ByteArrayOutputStream()
        small.compress(Bitmap.CompressFormat.PNG, 100, out)
        return out.toByteArray()
    }
}
