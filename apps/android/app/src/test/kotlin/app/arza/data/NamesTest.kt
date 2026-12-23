package app.arza.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class NamesTest {
    @Test
    fun aFilesNameFitsThePhonesDisk() {
        assertEquals("Lease 2027.pdf", fileName("Lease 2027.pdf"))
        assertEquals("a_b_c.txt", fileName("a/b:c.txt"))
        assertEquals("file", fileName(".."))
        val long = fileName("家庭アルバム".repeat(30) + "🎄.pdf")
        assertTrue(long.endsWith(".pdf"))
        assertTrue(long.startsWith("家庭アルバム"))
        assertTrue(long.encodeToByteArray().size <= 200)
    }

    @Test
    fun aServersAddressNeedsNoScheme() {
        assertEquals("https://arza.example.com", SessionStore.normalizeServer(" arza.example.com/ "))
        assertEquals("http://192.168.1.5:8080", SessionStore.normalizeServer("http://192.168.1.5:8080/"))
        assertEquals("", SessionStore.normalizeServer("  "))
    }
}
