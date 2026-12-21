const blank = (s) => s.replace(/[^\n]/g, " ")

const languages = {
  go: { quotes: ['"', "'"], raw: "`" },
  kotlin: { quotes: ['"', "'"], triple: true, nested: true, template: "${" },
  ts: { quotes: ['"', "'"], backtick: true, regex: true },
  tsx: { quotes: ['"', "'"], backtick: true, regex: true, jsx: true },
}

const beforeValue = /(^|[([{,;:=!&|?+\-*%~^<>]|=>|\b(return|typeof|case|in|of|do|else|void|delete|throw|new|await|yield|default))$/

export function read(text, name) {
  const lang = languages[name]
  const comments = []
  let code = ""
  let i = 0

  const keep = (n) => {
    code += text.slice(i, i + n)
    i += n
  }
  const hide = (end) => {
    code += blank(text.slice(i, end))
    i = end
  }
  const until = (mark, from) => {
    const at = text.indexOf(mark, from)
    return at < 0 ? text.length : at + mark.length
  }

  function comment() {
    let end
    if (text[i + 1] === "/") {
      const at = text.indexOf("\n", i)
      end = at < 0 ? text.length : at
    } else if (lang.nested) {
      let depth = 1
      end = i + 2
      while (end < text.length && depth) {
        if (text.startsWith("/*", end)) depth++
        else if (text.startsWith("*/", end)) depth--
        else {
          end++
          continue
        }
        end += 2
      }
    } else end = until("*/", i + 2)
    comments.push({ at: i, text: text.slice(i, end) })
    hide(end)
  }

  function quoted(close, opts) {
    keep(1)
    let start = i
    while (i < text.length) {
      if (opts.template && text.startsWith(opts.template, i)) {
        const at = i
        i = start
        hide(at)
        keep(opts.template.length)
        plain("}")
        start = i
      } else if (text[i] === "\\" && opts.escapes) i += 2
      else if (text.startsWith(close, i) || (text[i] === "\n" && !opts.lines)) break
      else i++
    }
    const at = Math.min(i, text.length)
    i = start
    hide(at)
    if (text.startsWith(close, i)) keep(close.length)
  }

  function regex() {
    let end = i + 1
    let set = false
    while (end < text.length && text[end] !== "\n") {
      if (text[end] === "\\") end++
      else if (text[end] === "[") set = true
      else if (text[end] === "]") set = false
      else if (text[end] === "/" && !set) return hide(end + 1)
      end++
    }
    keep(1)
  }

  function element() {
    keep(1)
    while (i < text.length && text[i] !== ">") {
      if (text.startsWith("/>", i)) return keep(2)
      if (text[i] === "{") {
        keep(1)
        plain("}")
      } else if (text[i] === '"' || text[i] === "'") quoted(text[i], { lines: true })
      else if (text.startsWith("//", i) || text.startsWith("/*", i)) comment()
      else keep(1)
    }
    keep(1)
    while (i < text.length) {
      if (text.startsWith("</", i)) return keep(until(">", i) - i)
      if (text[i] === "<") element()
      else if (text[i] === "{") {
        keep(1)
        plain("}")
      } else hide(i + 1)
    }
  }

  function plain(close) {
    let depth = 0
    while (i < text.length) {
      const c = text[i]
      if (close && c === close && depth === 0) return keep(1)
      if (c === "{") depth++
      if (c === "}") depth--
      if (text.startsWith("//", i) || text.startsWith("/*", i)) comment()
      else if (lang.triple && text.startsWith('"""', i)) {
        keep(2)
        quoted('"""', { lines: true, template: lang.template })
        while (text[i] === '"') keep(1)
      } else if (lang.quotes.includes(c)) quoted(c, { escapes: true, template: c === '"' && lang.template })
      else if (c === lang.raw) quoted(c, { lines: true })
      else if (c === "`" && lang.backtick) quoted(c, { lines: true, escapes: true, template: "${" })
      else if (lang.regex && c === "/" && beforeValue.test(code.trimEnd().slice(-12))) regex()
      else if (lang.jsx && /^<(>|[A-Za-z][\w.]*(?=[\s/>]))/.test(text.slice(i, i + 60)) && opensElement()) element()
      else keep(1)
    }
  }

  function opensElement() {
    if (/^<\w+(\s+extends\b|\s*,)/.test(text.slice(i, i + 80))) return false
    return beforeValue.test(code.trimEnd().slice(-12))
  }

  plain()
  return { code, comments }
}
