package uk.co.jdbnet.icetray.playback

import android.net.Uri
import android.os.Looper
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.Player
import androidx.media3.common.SimpleBasePlayer
import androidx.media3.common.util.UnstableApi
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import java.io.File

@UnstableApi
class GoBackingPlayer(looper: Looper) : SimpleBasePlayer(looper) {
    private var playing = false
    private var paused = false
    private var loading = false
    private var title = "IceTray"
    private var artist = "IceTray"
    private var artworkUri: Uri? = null
    private var streamId = ""

    // A station was just chosen and its state has not arrived yet.
    private var choosing = false

    fun applySession(
        playing: Boolean,
        paused: Boolean,
        loading: Boolean,
        title: String,
        artist: String,
        artworkPath: String?,
        streamId: String,
    ) {
        this.playing = playing
        this.paused = paused
        this.loading = loading
        this.title = title.ifBlank { "IceTray" }
        this.artist = artist.ifBlank { "IceTray" }
        this.artworkUri = artworkPath?.takeIf { it.isNotBlank() }?.let { Uri.fromFile(File(it)) }
        this.streamId = streamId
        choosing = false
        invalidateState()
    }

    override fun getState(): State {
        val playbackState = when {
            playing && !paused -> Player.STATE_READY
            paused -> Player.STATE_READY
            loading -> Player.STATE_BUFFERING
            else -> Player.STATE_IDLE
        }
        val playWhenReady = playing || loading
        val metadata = MediaMetadata.Builder()
            .setTitle(title)
            .setDisplayTitle(title)
            .setArtist(artist)
            .setAlbumTitle(artist)
            .apply { artworkUri?.let { setArtworkUri(it) } }
            .build()
        val mediaId = streamId.ifBlank { "icetray" }
        val item = MediaItem.Builder()
            .setMediaId(mediaId)
            .setMediaMetadata(metadata)
            .build()
        val itemData = MediaItemData.Builder(mediaId)
            .setMediaItem(item)
            .setMediaMetadata(metadata)
            .setDurationUs(C.TIME_UNSET)
            .setIsSeekable(false)
            .setIsDynamic(true)
            .build()
        val commands = Player.Commands.Builder()
            .addAll(
                Player.COMMAND_PLAY_PAUSE,
                Player.COMMAND_STOP,
                Player.COMMAND_SEEK_TO_NEXT,
                Player.COMMAND_SEEK_TO_PREVIOUS,
                Player.COMMAND_GET_CURRENT_MEDIA_ITEM,
                Player.COMMAND_GET_METADATA,
                Player.COMMAND_GET_TIMELINE,
                Player.COMMAND_PREPARE,
                Player.COMMAND_SET_MEDIA_ITEM,
            )
            .build()
        val builder = State.Builder()
            .setAvailableCommands(commands)
            .setPlayWhenReady(playWhenReady, Player.PLAY_WHEN_READY_CHANGE_REASON_REMOTE)
            .setPlaybackState(playbackState)
        if (playing || paused || loading) {
            builder.setPlaylist(listOf(itemData))
        }
        return builder.build()
    }

    override fun handlePrepare(): ListenableFuture<*> = Futures.immediateVoidFuture()

    override fun handleSetMediaItems(
        mediaItems: MutableList<MediaItem>,
        startIndex: Int,
        startPositionMs: Long,
    ): ListenableFuture<*> {
        val wanted = mediaItems.getOrNull(if (startIndex == C.INDEX_UNSET) 0 else startIndex)
        if (wanted != null) {
            choosing = true
            Transport.play(wanted.mediaId)
        }
        return Futures.immediateVoidFuture()
    }

    override fun handleSetPlayWhenReady(playWhenReady: Boolean): ListenableFuture<*> {
        if (playWhenReady && choosing) {
            return Futures.immediateVoidFuture()
        }
        val alreadyPlaying = (playing || loading) && !paused
        val alreadyPaused = paused
        if (playWhenReady && alreadyPlaying) {
            return Futures.immediateVoidFuture()
        }
        if (!playWhenReady && (alreadyPaused || (!playing && !loading))) {
            return Futures.immediateVoidFuture()
        }
        if (playWhenReady) {
            if (paused) {
                Transport.resume()
            } else {
                Transport.playLast()
            }
        } else {
            Transport.pause()
        }
        return Futures.immediateVoidFuture()
    }

    override fun handleStop(): ListenableFuture<*> {
        Transport.stop()
        return Futures.immediateVoidFuture()
    }

    override fun handleSeek(
        mediaItemIndex: Int,
        positionMs: Long,
        seekCommand: Int,
    ): ListenableFuture<*> {
        when (seekCommand) {
            Player.COMMAND_SEEK_TO_NEXT,
            Player.COMMAND_SEEK_TO_NEXT_MEDIA_ITEM,
            -> Transport.next()
            Player.COMMAND_SEEK_TO_PREVIOUS,
            Player.COMMAND_SEEK_TO_PREVIOUS_MEDIA_ITEM,
            -> Transport.previous()
        }
        return Futures.immediateVoidFuture()
    }
}
