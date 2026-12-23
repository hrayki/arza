package app.arza.ui

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Test

class ThemeTest {
    private val css = File("../../web/src/tokens.css").readText()

    private fun tokens(block: String) =
        Regex("""--([\w-]+): (#[0-9a-f]{6});""").findAll(css.substringAfter(block).substringBefore("}")).associate {
            it.groupValues[1] to it.groupValues[2]
        }

    private fun ArzaColors.named(): Map<String, Color> =
        mapOf(
            "muted-foreground" to mutedText,
            "faint" to faint,
            "border" to border,
            "input" to input,
            "card" to card,
            "muted" to muted,
            "accent" to accent,
            "popover" to popover,
            "link" to link,
            "rubric" to rubric,
            "rubric-soft" to rubricSoft,
            "azurite" to azurite,
            "ochre" to ochre,
            "ochre-soft" to ochreSoft,
            "earth" to earth,
            "sap" to sap,
            "verdigris" to verdigris,
            "indigo" to indigo,
            "slate" to slate,
            "chart-1" to cobalt,
            "chart-2" to malachite,
            "chart-3" to tyrian,
            "chart-4" to umber,
            "chart-5" to madder,
        )

    private fun hex(color: Color) = "#%06x".format(color.toArgb() and 0xFFFFFF)

    @Test
    fun aThingHasTheSameColourAsOnTheWeb() {
        val light = tokens(":root {")
        val dark = light + tokens(".dark {")
        for ((isDark, web) in listOf(false to light, true to dark)) {
            val here = colorsOf(isDark).named()
            assertEquals(here.keys.associateWith(web::get), here.mapValues { (_, color) -> hex(color) })
        }
    }

    @Test
    fun aTitleWithoutAPictureGetsTheSameCoverInBothApps() {
        val web = File("../../web/src/features/library/bits.tsx").readText().substringAfter("const pigments = [").substringBefore("]")
        assertEquals(Regex("#[0-9a-f]{6}").findAll(web).map { it.value }.toList(), pigments.map(::hex))
        assertEquals(65u * 31u + 98u, hashOf("Ab"))
    }
}
