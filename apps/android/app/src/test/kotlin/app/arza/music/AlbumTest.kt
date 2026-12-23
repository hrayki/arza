package app.arza.music

import org.junit.Assert.assertEquals
import org.junit.Test

class AlbumTest {
    private fun song(title: String, artist: String, disc: Int, track: Int, album: String = "x") =
        Track(title, title, artist, albumId = album, discNumber = disc, trackNumber = track)

    @Test
    fun anAlbumWithGuestsPlaysInTheOrderOfTheRecord() {
        val byArtist =
            listOf(
                song("Third", "Anna", 1, 3),
                song("Fifth", "Anna", 2, 1),
                song("Other", "Anna", 1, 1, album = "y"),
                song("Bonus b", "Ben", 2, 2),
                song("First", "Ben", 1, 1),
                song("bonus a", "Cleo", 2, 2),
                song("Second", "Cleo", 1, 2),
            )
        assertEquals(listOf("First", "Second", "Third", "Fifth", "bonus a", "Bonus b"), byArtist.ofAlbum("x").map { it.title })
        assertEquals(byArtist.ofAlbum("x"), MusicMedia.tracksOf("album:x", byArtist))
    }
}
