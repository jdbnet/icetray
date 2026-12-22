package uk.co.jdbnet.icetray.playback

import android.content.Context
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.util.UnstableApi
import androidx.media3.session.LibraryResult
import androidx.media3.session.MediaLibraryService
import androidx.media3.session.MediaLibraryService.MediaLibrarySession
import androidx.media3.session.MediaSession
import androidx.media3.session.SessionError
import com.google.common.collect.ImmutableList
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture

/**
 * What Android Auto can browse: one flat list of the saved stations. Picking one
 * plays it, and there is nothing else to do.
 */
@UnstableApi
internal class LibraryCallback(private val context: Context) : MediaLibrarySession.Callback {
    override fun onGetLibraryRoot(
        session: MediaLibrarySession,
        browser: MediaSession.ControllerInfo,
        params: MediaLibraryService.LibraryParams?,
    ): ListenableFuture<LibraryResult<MediaItem>> = Futures.immediateFuture(LibraryResult.ofItem(root(), params))

    override fun onGetChildren(
        session: MediaLibrarySession,
        browser: MediaSession.ControllerInfo,
        parentId: String,
        page: Int,
        pageSize: Int,
        params: MediaLibraryService.LibraryParams?,
    ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> {
        if (parentId != ROOT) {
            return Futures.immediateFuture(LibraryResult.ofError(SessionError.ERROR_BAD_VALUE))
        }
        val items = StationLibrary.stations(context)
            .drop(page * pageSize)
            .take(pageSize)
            .map { item(it) }
        return Futures.immediateFuture(LibraryResult.ofItemList(ImmutableList.copyOf(items), params))
    }

    override fun onGetItem(
        session: MediaLibrarySession,
        browser: MediaSession.ControllerInfo,
        mediaId: String,
    ): ListenableFuture<LibraryResult<MediaItem>> {
        val found = if (mediaId == ROOT) root() else StationLibrary.stations(context).firstOrNull { it.id == mediaId }?.let { item(it) }
        return Futures.immediateFuture(
            found?.let { LibraryResult.ofItem(it, null) } ?: LibraryResult.ofError(SessionError.ERROR_BAD_VALUE),
        )
    }

    /** A pick from the list, or a spoken request, which arrives as a search query. */
    override fun onAddMediaItems(
        mediaSession: MediaSession,
        controller: MediaSession.ControllerInfo,
        mediaItems: MutableList<MediaItem>,
    ): ListenableFuture<MutableList<MediaItem>> {
        val stations = StationLibrary.stations(context)
        val resolved = mediaItems.map { wanted ->
            val query = wanted.requestMetadata.searchQuery
            if (query == null) {
                wanted
            } else {
                val match = stations.firstOrNull { it.name.equals(query, ignoreCase = true) }
                    ?: stations.firstOrNull { it.name.contains(query, ignoreCase = true) }
                    ?: stations.firstOrNull { it.id == StationLibrary.lastStationId(context) }
                    ?: stations.firstOrNull()
                match?.let { item(it) } ?: wanted
            }
        }
        return Futures.immediateFuture(resolved.toMutableList())
    }

    private fun root(): MediaItem = MediaItem.Builder()
        .setMediaId(ROOT)
        .setMediaMetadata(
            MediaMetadata.Builder()
                .setTitle("Stations")
                .setIsBrowsable(true)
                .setIsPlayable(false)
                .setMediaType(MediaMetadata.MEDIA_TYPE_FOLDER_RADIO_STATIONS)
                .build(),
        )
        .build()

    private fun item(station: Station): MediaItem {
        val metadata = MediaMetadata.Builder()
            .setTitle(station.name)
            .setIsBrowsable(false)
            .setIsPlayable(true)
            .setMediaType(MediaMetadata.MEDIA_TYPE_RADIO_STATION)
        station.artworkPath?.let { path ->
            StationLibrary.thumbnail(path)?.let { metadata.setArtworkData(it, MediaMetadata.PICTURE_TYPE_FRONT_COVER) }
        }
        return MediaItem.Builder().setMediaId(station.id).setMediaMetadata(metadata.build()).build()
    }

    private companion object {
        const val ROOT = "stations"
    }
}
