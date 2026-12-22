package uk.co.jdbnet.icetray.playback

import android.content.Context
import android.content.Intent
import android.os.Handler
import android.os.Looper
import org.json.JSONObject
import uk.co.jdbnet.icetray.NativeBridge
import uk.co.jdbnet.icetray.PlaybackSessionHub

/**
 * Sends playback commands to whoever owns playback. That is the Go app once the
 * activity has started it. Before that, as when Android Auto connects on its own,
 * this object keeps the state itself and drives the service with the same payload
 * that Go would send.
 */
internal object Transport {
    @Volatile
    private var goAttached = false

    private val main = Handler(Looper.getMainLooper())
    private var station: Station? = null
    private var playing = false
    private var paused = false
    private var loading = false
    private var title = ""

    /** Called once the activity has started Go. Anything playing carries on under Go. */
    fun attachGo() {
        val resume = station?.takeIf { playing || loading }
        val wasStandalone = station != null
        goAttached = true
        station = null
        playing = false
        paused = false
        loading = false
        // Go queues this until it is ready. The same URL keeps the current player.
        if (resume != null) {
            NativeBridge.nativePlay(resume.id)
        } else if (wasStandalone) {
            PlaybackSessionHub.dispatch(payload(null))
        }
    }

    fun play(id: String) {
        if (goAttached) {
            NativeBridge.nativePlay(id)
            return
        }
        val next = stations().firstOrNull { it.id == id } ?: return
        start(next)
    }

    fun playLast() {
        if (goAttached) {
            NativeBridge.nativePlayLast()
            return
        }
        val context = PlaybackSessionHub.appContext() ?: return
        val all = stations()
        val last = StationLibrary.lastStationId(context)
        start(all.firstOrNull { it.id == last } ?: all.firstOrNull() ?: return)
    }

    fun pause() {
        if (goAttached) {
            NativeBridge.nativePause()
            return
        }
        if (station == null || paused) return
        paused = true
        playing = false
        loading = false
        publish()
    }

    fun resume() {
        if (goAttached) {
            NativeBridge.nativeResume()
            return
        }
        start(station ?: return)
    }

    fun stop() {
        if (goAttached) {
            NativeBridge.nativeStop()
            return
        }
        station = null
        playing = false
        paused = false
        loading = false
        title = ""
        publish()
    }

    fun next() {
        if (goAttached) NativeBridge.nativeNext() else step(1)
    }

    fun previous() {
        if (goAttached) NativeBridge.nativePrevious() else step(-1)
    }

    /** The activity has gone; only Go needs telling if it was running. */
    fun taskRemoved() {
        if (goAttached) NativeBridge.nativeStopIfBound() else stop()
    }

    fun ready() {
        if (goAttached) {
            NativeBridge.nativeExoReady()
            return
        }
        main.post {
            if (station == null || paused || playing) return@post
            playing = true
            loading = false
            publish()
        }
    }

    fun title(url: String, value: String) {
        if (goAttached) {
            NativeBridge.nativeExoTitle(url, value)
            return
        }
        if (station?.url != url || title == value) return
        title = value
        publish()
    }

    fun problem(url: String, message: String) {
        if (goAttached) {
            NativeBridge.nativeExoProblem(url, message)
            return
        }
        if (station?.url != url || paused || loading) return
        playing = false
        loading = true
        publish()
    }

    private fun stations(): List<Station> =
        PlaybackSessionHub.appContext()?.let { StationLibrary.stations(it) } ?: emptyList()

    private fun step(delta: Int) {
        val all = stations()
        if (all.isEmpty()) return
        val index = all.indexOfFirst { it.id == station?.id }
        start(all[if (index < 0) 0 else (index + delta + all.size) % all.size])
    }

    private fun start(next: Station) {
        val context = PlaybackSessionHub.appContext() ?: return
        if (station?.id != next.id) title = ""
        station = next
        paused = false
        playing = false
        loading = true
        StationLibrary.rememberStation(context, next.id)
        publish()
        startService(context)
    }

    // Keeps playback alive if the browser that asked for it disconnects.
    private fun startService(context: Context) {
        runCatching {
            context.startForegroundService(
                Intent(context, PlaybackService::class.java).apply { action = PlaybackService.ACTION_START },
            )
        }
    }

    private fun publish() {
        PlaybackSessionHub.dispatch(payload(station))
    }

    private fun payload(current: Station?): JSONObject {
        val context = PlaybackSessionHub.appContext()
        return JSONObject()
            .put("playing", playing)
            .put("paused", paused)
            .put("loading", loading)
            .put("streamId", current?.id ?: "")
            .put("streamUrl", current?.url ?: "")
            .put("crossfadeMs", context?.let { StationLibrary.crossfadeMs(it) } ?: 0)
            .put("title", title.ifBlank { current?.name ?: "" })
            .put("artist", current?.name ?: "")
            .put("artworkPath", current?.artworkPath ?: "")
            .put("notification", current != null)
    }
}
