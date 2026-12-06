#!/usr/bin/env python3
"""Render captured ANSI (SGR only) terminal output as a terminal-window SVG."""
import argparse
import html
import re
import unicodedata

BG = "#011627"
FG = "#d6deeb"
CHROME = "#0b2942"

BASIC = [
    "#011627", "#ef5350", "#22da6e", "#c5e478", "#82aaff", "#c792ea", "#21c7a8", "#d6deeb",
    "#575656", "#ef5350", "#22da6e", "#ffeb95", "#82aaff", "#c792ea", "#7fdbca", "#ffffff",
]


def xterm256(n):
    if n < 16:
        return BASIC[n]
    if n < 232:
        n -= 16
        steps = [0, 95, 135, 175, 215, 255]
        return "#%02x%02x%02x" % (steps[n // 36], steps[(n // 6) % 6], steps[n % 6])
    v = 8 + (n - 232) * 10
    return "#%02x%02x%02x" % (v, v, v)


class Style:
    __slots__ = ("fg", "bg", "bold", "dim", "italic", "underline", "inverse")

    def __init__(self):
        self.reset()

    def reset(self):
        self.fg = None
        self.bg = None
        self.bold = self.dim = self.italic = self.underline = self.inverse = False

    def key(self):
        return (self.fg, self.bg, self.bold, self.dim, self.italic, self.underline, self.inverse)

    def apply(self, params):
        p = [int(x) if x else 0 for x in params.split(";")] if params else [0]
        i = 0
        while i < len(p):
            c = p[i]
            if c == 0:
                self.reset()
            elif c == 1:
                self.bold = True
            elif c == 2:
                self.dim = True
            elif c == 3:
                self.italic = True
            elif c == 4:
                self.underline = True
            elif c == 7:
                self.inverse = True
            elif c == 22:
                self.bold = self.dim = False
            elif c == 23:
                self.italic = False
            elif c == 24:
                self.underline = False
            elif c == 27:
                self.inverse = False
            elif 30 <= c <= 37:
                self.fg = BASIC[c - 30]
            elif 90 <= c <= 97:
                self.fg = BASIC[c - 90 + 8]
            elif c == 39:
                self.fg = None
            elif 40 <= c <= 47:
                self.bg = BASIC[c - 40]
            elif 100 <= c <= 107:
                self.bg = BASIC[c - 100 + 8]
            elif c == 49:
                self.bg = None
            elif c in (38, 48) and i + 1 < len(p):
                if p[i + 1] == 5 and i + 2 < len(p):
                    col = xterm256(p[i + 2])
                    i += 2
                elif p[i + 1] == 2 and i + 4 < len(p):
                    col = "#%02x%02x%02x" % (p[i + 2], p[i + 3], p[i + 4])
                    i += 4
                else:
                    col = None
                if c == 38:
                    self.fg = col
                else:
                    self.bg = col
            i += 1


TOKEN = re.compile(r"\x1b\[([0-9;?]*)([A-Za-z])|\x1b\]8;[^;]*;[^\x1b\x07]*(?:\x1b\\|\x07)|\x1b\][^\x07\x1b]*(?:\x1b\\|\x07)")


def width(ch):
    if unicodedata.combining(ch):
        return 0
    if ch == "️":
        return 0
    return 2 if unicodedata.east_asian_width(ch) in ("W", "F") else 1


def parse(text, cols):
    """Return rows of cells: (char, cell_width, style_key)."""
    style = Style()
    rows = []
    for line in text.split("\n"):
        row = []
        used = 0
        pos = 0
        for m in list(TOKEN.finditer(line)) + [None]:
            end = m.start() if m else len(line)
            for ch in line[pos:end]:
                if ch == "\r":
                    continue
                w = width(ch)
                if w and used + w > cols:
                    rows.append(row)
                    row, used = [], 0
                row.append((ch, w, style.key()))
                used += w
            if m is None:
                break
            if m.group(2) == "m":
                style.apply(m.group(1))
            pos = m.end()
        rows.append(row)
    while rows and not rows[-1]:
        rows.pop()
    return rows


def render(rows, cols, title, font_size):
    cw = font_size * 0.602
    lh = font_size * 1.22
    pad_x, pad_top, pad_bottom, bar = 22, 18, 20, 36
    w = round(cols * cw + pad_x * 2)
    h = round(bar + pad_top + len(rows) * lh + pad_bottom)
    out = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}">',
        "<g>",
        f'<rect width="{w}" height="{h}" rx="10" fill="{BG}"/>',
        f'<path d="M0 10a10 10 0 0 1 10-10h{w - 20}a10 10 0 0 1 10 10v{bar - 10}h-{w}z" fill="{CHROME}"/>',
    ]
    for i, colr in enumerate(("#ff5f57", "#febc2e", "#28c840")):
        out.append(f'<circle cx="{20 + i * 20}" cy="{bar / 2}" r="6" fill="{colr}"/>')
    if title:
        out.append(
            f'<text x="{w / 2}" y="{bar / 2 + 4.5}" text-anchor="middle" fill="#8badc1" '
            f'font-family="DejaVu Sans, sans-serif" font-size="13">{html.escape(title)}</text>'
        )
    out.append(f'<g font-family="DejaVu Sans Mono, monospace" font-size="{font_size}" xml:space="preserve">')
    for r, row in enumerate(rows):
        y = bar + pad_top + r * lh
        base = y + font_size
        col = 0
        runs = []
        for ch, cwid, key in row:
            if runs and runs[-1][0] == key:
                runs[-1][1].append((ch, col))
            else:
                runs.append([key, [(ch, col)]])
            col += cwid
        for key, chars in runs:
            fg, bg, bold, dim, italic, underline, inverse = key
            fgc, bgc = fg or FG, bg
            if inverse:
                fgc, bgc = (bg or BG), (fg or FG)
            if bgc:
                x0 = pad_x + chars[0][1] * cw
                x1 = pad_x + (chars[-1][1] + width(chars[-1][0]) or 1) * cw
                out.append(f'<rect x="{x0:.1f}" y="{y + 1:.1f}" width="{x1 - x0:.1f}" height="{lh:.1f}" fill="{bgc}"/>')
            # One element per word, each pinned to its cell: renderers do not all
            # honour per-glyph x lists, and fallback glyphs have other advances.
            # Box-drawing and wide glyphs get an element each so a fallback font
            # cannot push the rest of the run off the grid.
            segs = []
            for c, x in chars:
                solo = width(c) == 2 or not (c.isascii())
                if c == " ":
                    segs.append(None)
                    continue
                if solo or not segs or segs[-1] is None or segs[-1][2]:
                    segs.append([x, c, solo])
                else:
                    segs[-1][1] += c
            attrs = f'fill="{fgc}"'
            if bold:
                attrs += ' font-weight="bold"'
            if dim:
                attrs += ' fill-opacity="0.6"'
            if italic:
                attrs += ' font-style="italic"'
            if underline:
                attrs += ' text-decoration="underline"'
            for seg in segs:
                if seg is None:
                    continue
                x, txt, solo = seg
                extra = ""
                if solo and width(txt[0]) == 2:
                    extra = ' font-family="Noto Color Emoji"'
                out.append(
                    f'<text x="{pad_x + x * cw:.1f}" y="{base:.1f}" {attrs}{extra}>{html.escape(txt)}</text>'
                )
    out.append("</g></g></svg>")
    return "\n".join(out)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("input")
    ap.add_argument("output")
    ap.add_argument("--cols", type=int, default=100)
    ap.add_argument("--lines", default="", help="1-based inclusive source line range a:b")
    ap.add_argument("--title", default="")
    ap.add_argument("--font-size", type=float, default=14)
    ap.add_argument("--fit", action="store_true", help="shrink cols to the widest row")
    a = ap.parse_args()
    with open(a.input, encoding="utf-8") as f:
        text = f.read()
    if a.lines:
        lo, hi = a.lines.split(":")
        src = text.split("\n")
        text = "\n".join(src[int(lo) - 1:int(hi) if hi else None])
    rows = parse(text, a.cols)
    cols = a.cols
    if a.fit:
        cols = max((sum(c[1] for c in row) for row in rows), default=1)
    with open(a.output, "w", encoding="utf-8") as f:
        f.write(render(rows, cols, a.title, a.font_size))


if __name__ == "__main__":
    main()
