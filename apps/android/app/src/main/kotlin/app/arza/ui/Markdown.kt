package app.arza.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.ClickableText
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

sealed interface MarkdownBlock {
    data class Heading(val level: Int, val text: String) : MarkdownBlock

    data class Paragraph(val text: String) : MarkdownBlock

    data class Bullet(val text: String) : MarkdownBlock

    data class Numbered(val number: String, val text: String) : MarkdownBlock

    data class CheckItem(val lineIndex: Int, val checked: Boolean, val text: String) : MarkdownBlock

    data class Quote(val text: String) : MarkdownBlock

    data class Code(val text: String) : MarkdownBlock

    data object Rule : MarkdownBlock
}

sealed interface InlineToken {
    data class Plain(val text: String) : InlineToken

    data class Bold(val text: String) : InlineToken

    data class Italic(val text: String) : InlineToken

    data class Code(val text: String) : InlineToken

    data class Link(val label: String, val target: String) : InlineToken
}

object MarkdownParser {
    private val headingRe = Regex("""^(#{1,4})\s+(.*)$""")
    private val checkRe = Regex("""^\s*[-*]\s+\[([ xX])]\s+(.*)$""")
    private val bulletRe = Regex("""^\s*[-*•]\s+(.*)$""")
    private val numberedRe = Regex("""^\s*(\d+\.)\s+(.*)$""")
    private val ruleRe = Regex("""^\s*(?:---|\*\*\*|___)\s*$""")
    private val inlineRe = Regex("""\[([^]]+)]\(([^)\s]+)\)|`([^`]+)`|\*\*([^*]+)\*\*|\*([^*]+)\*|_([^_]+)_""")

    fun parse(markdown: String): List<MarkdownBlock> {
        val lines = markdown.replace("\r\n", "\n").split("\n")
        val out = mutableListOf<MarkdownBlock>()
        val para = mutableListOf<String>()
        var inCode = false
        val codeLines = mutableListOf<String>()

        fun flushPara() {
            if (para.isNotEmpty()) {
                out += MarkdownBlock.Paragraph(para.joinToString("\n"))
                para.clear()
            }
        }

        for ((idx, line) in lines.withIndex()) {
            val trimmed = line.trim()
            if (trimmed.startsWith("```")) {
                flushPara()
                if (inCode) {
                    out += MarkdownBlock.Code(codeLines.joinToString("\n"))
                    codeLines.clear()
                    inCode = false
                } else {
                    inCode = true
                }
                continue
            }
            if (inCode) {
                codeLines += line
                continue
            }
            if (trimmed.isEmpty()) {
                flushPara()
                continue
            }
            if (ruleRe.matches(trimmed)) {
                flushPara()
                out += MarkdownBlock.Rule
                continue
            }
            headingRe.matchEntire(trimmed)?.let { m ->
                flushPara()
                out += MarkdownBlock.Heading(m.groupValues[1].length, m.groupValues[2].trim())
                continue
            }
            checkRe.matchEntire(line)?.let { m ->
                flushPara()
                out += MarkdownBlock.CheckItem(idx, m.groupValues[1].equals("x", ignoreCase = true), m.groupValues[2].trim())
                continue
            }
            bulletRe.matchEntire(line)?.let { m ->
                flushPara()
                out += MarkdownBlock.Bullet(m.groupValues[1].trim())
                continue
            }
            numberedRe.matchEntire(line)?.let { m ->
                flushPara()
                out += MarkdownBlock.Numbered(m.groupValues[1], m.groupValues[2].trim())
                continue
            }
            if (trimmed.startsWith(">")) {
                flushPara()
                out += MarkdownBlock.Quote(trimmed.removePrefix(">").trim())
                continue
            }
            para += line
        }
        if (inCode && codeLines.isNotEmpty()) out += MarkdownBlock.Code(codeLines.joinToString("\n"))
        flushPara()
        return out
    }

    fun parseInline(text: String): List<InlineToken> {
        val out = mutableListOf<InlineToken>()
        var cursor = 0
        for (m in inlineRe.findAll(text)) {
            if (m.range.first > cursor) out += InlineToken.Plain(text.substring(cursor, m.range.first))
            when {
                m.groupValues[1].isNotEmpty() -> out += InlineToken.Link(m.groupValues[1], m.groupValues[2])
                m.groupValues[3].isNotEmpty() -> out += InlineToken.Code(m.groupValues[3])
                m.groupValues[4].isNotEmpty() -> out += InlineToken.Bold(m.groupValues[4])
                m.groupValues[5].isNotEmpty() -> out += InlineToken.Italic(m.groupValues[5])
                m.groupValues[6].isNotEmpty() -> out += InlineToken.Italic(m.groupValues[6])
            }
            cursor = m.range.last + 1
        }
        if (cursor < text.length) out += InlineToken.Plain(text.substring(cursor))
        return out
    }

    fun toggleCheckLine(markdown: String, lineIndex: Int): String {
        val lines = markdown.replace("\r\n", "\n").split("\n").toMutableList()
        if (lineIndex !in lines.indices) return markdown
        val line = lines[lineIndex]
        lines[lineIndex] =
            when {
                line.contains("[ ]") -> line.replaceFirst("[ ]", "[x]")
                line.contains("[x]") -> line.replaceFirst("[x]", "[ ]")
                line.contains("[X]") -> line.replaceFirst("[X]", "[ ]")
                else -> line
            }
        return lines.joinToString("\n")
    }

    fun htmlToBlocks(html: String): List<MarkdownBlock> {
        val cleaned =
            html
                .replace(Regex("""<script[\s\S]*?</script>""", RegexOption.IGNORE_CASE), "")
                .replace(Regex("""<style[\s\S]*?</style>""", RegexOption.IGNORE_CASE), "")
                .replace(Regex("""<br\s*/?>""", RegexOption.IGNORE_CASE), "\n")
                .replace(Regex("""<h1[^>]*>([\s\S]*?)</h1>""", RegexOption.IGNORE_CASE)) { "\n\n# ${stripTags(it.groupValues[1])}\n\n" }
                .replace(Regex("""<h2[^>]*>([\s\S]*?)</h2>""", RegexOption.IGNORE_CASE)) { "\n\n## ${stripTags(it.groupValues[1])}\n\n" }
                .replace(Regex("""<h[3-6][^>]*>([\s\S]*?)</h[3-6]>""", RegexOption.IGNORE_CASE)) {
                    "\n\n### ${stripTags(it.groupValues[1])}\n\n"
                }
                .replace(Regex("""<blockquote[^>]*>([\s\S]*?)</blockquote>""", RegexOption.IGNORE_CASE)) {
                    "\n\n> ${stripTags(it.groupValues[1])}\n\n"
                }
                .replace(Regex("""<li[^>]*>([\s\S]*?)</li>""", RegexOption.IGNORE_CASE)) { "\n- ${stripTags(it.groupValues[1])}" }
                .replace(Regex("""</(?:p|div|section|article|figure|figcaption)>""", RegexOption.IGNORE_CASE), "\n\n")
                .replace(Regex("""<[^>]+>"""), "")
        val normalized =
            decodeEntities(cleaned).replace("\r\n", "\n").lines().joinToString("\n") { it.replace(Regex("""[ \t]+"""), " ").trim() }
        return parse(normalized)
    }

    private fun stripTags(s: String): String = decodeEntities(s.replace(Regex("""<[^>]+>"""), " ")).replace(Regex("""\s+"""), " ").trim()

    private fun decodeEntities(s: String): String =
        s.replace("&nbsp;", " ")
            .replace("&amp;", "&")
            .replace("&lt;", "<")
            .replace("&gt;", ">")
            .replace("&quot;", "\"")
            .replace("&#39;", "'")
            .replace("&rsquo;", "’")
            .replace("&lsquo;", "‘")
            .replace("&rdquo;", "”")
            .replace("&ldquo;", "“")
            .replace("&mdash;", "—")
            .replace("&ndash;", "–")
            .replace("&hellip;", "…")
}

@Suppress("DEPRECATION")
@Composable
fun MarkdownDocument(
    blocks: List<MarkdownBlock>,
    modifier: Modifier = Modifier,
    serifBody: Boolean = false,
    onOpenArzaLink: (String) -> Unit = {},
    onToggleCheck: ((Int) -> Unit)? = null,
) {
    val colors = LocalArzaColors.current
    val uriHandler = LocalUriHandler.current
    val bodyStyle =
        if (serifBody) {
            TextStyle(
                fontFamily = Serif,
                fontSize = 19.sp,
                lineHeight = 30.sp,
                color = MaterialTheme.colorScheme.onBackground,
            )
        } else {
            MaterialTheme.typography.bodyLarge.copy(color = MaterialTheme.colorScheme.onBackground, lineHeight = 25.sp)
        }

    fun buildInline(text: String, struck: Boolean = false): AnnotatedString = buildAnnotatedString {
        for (tok in MarkdownParser.parseInline(text)) {
            when (tok) {
                is InlineToken.Plain -> {
                    val st = if (struck) SpanStyle(textDecoration = TextDecoration.LineThrough, color = colors.mutedText) else SpanStyle()
                    pushStyle(st)
                    append(tok.text)
                    pop()
                }
                is InlineToken.Bold -> {
                    pushStyle(SpanStyle(fontWeight = FontWeight.SemiBold))
                    append(tok.text)
                    pop()
                }
                is InlineToken.Italic -> {
                    pushStyle(SpanStyle(fontStyle = FontStyle.Italic))
                    append(tok.text)
                    pop()
                }
                is InlineToken.Code -> {
                    pushStyle(
                        SpanStyle(
                            fontFamily = FontFamily.Monospace,
                            background = colors.surfaceRaised,
                            fontSize = 14.sp,
                        )
                    )
                    append(" ${tok.text} ")
                    pop()
                }
                is InlineToken.Link -> {
                    val isArza = tok.target.startsWith("arza:")
                    val tag = if (isArza) "ARZA" else "URL"
                    val annotation = if (isArza) tok.target.removePrefix("arza:") else tok.target
                    pushStringAnnotation(tag, annotation)
                    pushStyle(
                        SpanStyle(
                            color = colors.azurite,
                            textDecoration = TextDecoration.Underline,
                            fontWeight = if (isArza) FontWeight.Medium else FontWeight.Normal,
                        )
                    )
                    append(tok.label)
                    pop()
                    pop()
                }
            }
        }
    }

    fun handleClick(annotated: AnnotatedString, offset: Int) {
        annotated.getStringAnnotations("ARZA", offset, offset).firstOrNull()?.let {
            onOpenArzaLink(it.item)
            return
        }
        annotated.getStringAnnotations("URL", offset, offset).firstOrNull()?.let { runCatching { uriHandler.openUri(it.item) } }
    }

    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        for (block in blocks) {
            when (block) {
                is MarkdownBlock.Heading -> {
                    val style =
                        when (block.level) {
                            1 -> MaterialTheme.typography.headlineMedium
                            2 -> MaterialTheme.typography.titleLarge
                            else -> MaterialTheme.typography.titleMedium.copy(fontFamily = Serif, fontSize = 20.sp)
                        }
                    Spacer(Modifier.height(2.dp))
                    Text(block.text, style = style, color = MaterialTheme.colorScheme.onBackground)
                }
                is MarkdownBlock.Paragraph -> {
                    val annotated = buildInline(block.text)
                    ClickableText(text = annotated, style = bodyStyle, onClick = { handleClick(annotated, it) })
                }
                is MarkdownBlock.Bullet -> {
                    val annotated = buildInline(block.text)
                    Row(modifier = Modifier.fillMaxWidth()) {
                        Text(
                            "·",
                            style = bodyStyle.copy(fontWeight = FontWeight.Bold),
                            color = colors.rubric,
                            modifier = Modifier.width(18.dp),
                        )
                        ClickableText(
                            text = annotated,
                            style = bodyStyle,
                            modifier = Modifier.weight(1f),
                            onClick = { handleClick(annotated, it) },
                        )
                    }
                }
                is MarkdownBlock.Numbered -> {
                    val annotated = buildInline(block.text)
                    Row(modifier = Modifier.fillMaxWidth()) {
                        Text(block.number, style = bodyStyle, color = colors.mutedText, modifier = Modifier.width(26.dp))
                        ClickableText(
                            text = annotated,
                            style = bodyStyle,
                            modifier = Modifier.weight(1f),
                            onClick = { handleClick(annotated, it) },
                        )
                    }
                }
                is MarkdownBlock.CheckItem -> {
                    val annotated = buildInline(block.text, struck = block.checked)
                    Row(
                        modifier =
                            Modifier.fillMaxWidth()
                                .let { m -> if (onToggleCheck != null) m.clickable { onToggleCheck(block.lineIndex) } else m }
                                .padding(vertical = 2.dp),
                        verticalAlignment = Alignment.Top,
                    ) {
                        Box(
                            modifier =
                                Modifier.padding(top = 3.dp)
                                    .size(19.dp)
                                    .clip(RoundedCornerShape(5.dp))
                                    .background(if (block.checked) colors.earth else Color.Transparent)
                                    .border(1.5.dp, if (block.checked) colors.earth else colors.mutedText, RoundedCornerShape(5.dp)),
                            contentAlignment = Alignment.Center,
                        ) {
                            if (block.checked) Icon(Icons.Default.Check, null, tint = Color.White, modifier = Modifier.size(13.dp))
                        }
                        Spacer(Modifier.width(10.dp))
                        ClickableText(
                            text = annotated,
                            style = bodyStyle,
                            modifier = Modifier.weight(1f),
                            onClick = { offset ->
                                val hasLink =
                                    annotated.getStringAnnotations("ARZA", offset, offset).isNotEmpty() ||
                                        annotated.getStringAnnotations("URL", offset, offset).isNotEmpty()
                                if (hasLink) handleClick(annotated, offset) else onToggleCheck?.invoke(block.lineIndex)
                            },
                        )
                    }
                }
                is MarkdownBlock.Quote -> {
                    Row(modifier = Modifier.fillMaxWidth().padding(vertical = 2.dp)) {
                        Box(modifier = Modifier.width(3.dp).height(24.dp).clip(RoundedCornerShape(2.dp)).background(colors.ochre))
                        Spacer(Modifier.width(12.dp))
                        Text(
                            block.text,
                            style = bodyStyle.copy(fontStyle = FontStyle.Italic),
                            color = colors.mutedText,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
                is MarkdownBlock.Code -> {
                    Box(
                        modifier =
                            Modifier.fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(colors.surfaceRaised)
                                .border(1.dp, colors.border, RoundedCornerShape(10.dp))
                                .padding(12.dp)
                    ) {
                        Text(
                            block.text,
                            style = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 13.sp, lineHeight = 19.sp),
                            color = MaterialTheme.colorScheme.onBackground,
                        )
                    }
                }
                MarkdownBlock.Rule -> HorizontalDivider(color = colors.border, thickness = 1.dp)
            }
        }
    }
}
