package app.arza.data

import org.junit.Assert.assertEquals
import org.junit.Test

class ApiErrorsTest {
    @Test
    fun aRuleTheServerEnforcesIsShownAsAPlainSentence() {
        val body = """{"title":"Unprocessable Entity","status":422,"detail":"properties.due_time: expected HH:MM (24h), got \"25:99\""}"""
        assertEquals("Due time: expected HH:MM (24h), got \"25:99\"", ApiErrors.message(422, body))
    }

    @Test
    fun aSchemaErrorNamesTheFieldNotTheGenericDetail() {
        val body =
            """{"title":"Unprocessable Entity","status":422,"detail":"validation failed","errors":[{"message":"expected string","location":"body.title","value":5}]}"""
        assertEquals("Title: expected string", ApiErrors.message(422, body))
    }

    @Test
    fun conflictsAndMissingItemsDoNotLeakServerWording() {
        val conflict = """{"title":"Conflict","status":409,"detail":"version conflict: entity is at version 1"}"""
        assertEquals("That changed somewhere else", ApiErrors.message(409, conflict))
        assertEquals("That isn't here any more", ApiErrors.message(404, """{"title":"Not Found","status":404,"detail":"not found"}"""))
    }

    @Test
    fun aProxyErrorPageFallsBackToTheStatus() {
        assertEquals("The server isn't answering", ApiErrors.message(502, "<html><body>Bad Gateway</body></html>"))
    }
}
