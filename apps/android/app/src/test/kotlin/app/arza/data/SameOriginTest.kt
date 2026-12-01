package app.arza.data

import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SameOriginTest {
    @Test
    fun theSessionGoesOnlyToTheSignedInServer() {
        val server = "https://arza.example.org"
        assertTrue(Api.sameOrigin("https://arza.example.org/api/v1/files/1/content".toHttpUrl(), server))
        assertFalse(Api.sameOrigin("https://upload.wikimedia.org/cover.jpg".toHttpUrl(), server))
        assertFalse(Api.sameOrigin("http://arza.example.org/api/v1/notifications".toHttpUrl(), server))
        assertFalse(Api.sameOrigin("https://arza.example.org.evil.test/api".toHttpUrl(), server))
        assertTrue(Api.sameOrigin("http://192.168.1.20:7700/api/v1/search".toHttpUrl(), "http://192.168.1.20:7700/"))
        assertFalse(Api.sameOrigin("http://192.168.1.20:8080/api/v1/search".toHttpUrl(), "http://192.168.1.20:7700"))
    }
}
