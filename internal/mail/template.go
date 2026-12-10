package mail

import (
	"embed"
	"fmt"
	"html"
	"io/fs"
	"strings"
	"unicode/utf8"
)

// Letter is the content of one of Space's emails, rendered both as plain
// text and as HTML in design B "Sarang" of the email canvas (50a3046c12de):
// a honeycomb band with Ace's island carrying the message, a card, a black
// button shaped like the island, and the HIMASIF footer.
type Letter struct {
	To      string
	Subject string
	// Preheader is the line inbox lists show after the subject.
	Preheader string
	// Base is the instance's public URL (SPACE_PUBLIC_URL): the images
	// come from Base/mail/ and the footer links to it. Without it the
	// letter has no images, only their fallback colors.
	Base string
	// Island is Ace's short line in the island above the card.
	Island  string
	Heading string
	// Paragraphs come first; then Stats, Facts and Table when given; then
	// the Button; Notes last, in smaller type.
	Paragraphs []string
	Stats      []Stat
	Facts      []Fact
	Table      *Table
	Button     *Button
	Notes      []string
}

// Button is the one action of a letter. Its URL is also written out in
// full, for clients that strip links and for copying.
type Button struct {
	Label string
	URL   string
}

// Fact is one row of the label/value box ("Divisi: Mediatek").
type Fact struct{ Label, Value string }

// Stat is one big number with its label ("18 tugas selesai").
type Stat struct{ Value, Label string }

// Table is a small table: the first column is a name, the others numbers.
type Table struct {
	Head []string
	Rows [][]string
}

// Assets are the images the letters show, served by the server at
// /mail/{name} (AssetPath) so mail clients load them from Space itself,
// never from a third party.
//
//go:embed assets/*.png
var assets embed.FS

// Assets returns the letters' images, by file name.
func Assets() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

// AssetPath is where the server serves Assets.
const AssetPath = "/mail/"

// Message renders the letter.
func (l Letter) Message() Message {
	return Message{To: l.To, Subject: l.Subject, Text: l.text(), HTML: l.html()}
}

// text is the plain part: the same content in the same order.
func (l Letter) text() string {
	var b strings.Builder
	b.WriteString(l.Heading + "\n\n")
	for _, p := range l.Paragraphs {
		b.WriteString(p + "\n\n")
	}
	if len(l.Stats) > 0 {
		parts := make([]string, len(l.Stats))
		for i, s := range l.Stats {
			parts[i] = s.Value + " " + s.Label
		}
		b.WriteString(strings.Join(parts, ", ") + "\n\n")
	}
	if len(l.Facts) > 0 {
		for _, f := range l.Facts {
			b.WriteString(f.Label + ": " + f.Value + "\n")
		}
		b.WriteString("\n")
	}
	if t := l.Table; t != nil && len(t.Rows) > 0 {
		for _, r := range t.Rows {
			var cells []string
			for i := 1; i < len(r) && i < len(t.Head); i++ {
				cells = append(cells, r[i]+" "+strings.ToLower(t.Head[i]))
			}
			b.WriteString(r[0] + ": " + strings.Join(cells, ", ") + "\n")
		}
		b.WriteString("\n")
	}
	if l.Button != nil {
		b.WriteString(l.Button.Label + ":\n" + l.Button.URL + "\n\n")
	}
	for _, n := range l.Notes {
		b.WriteString(n + "\n\n")
	}
	b.WriteString("—\nSpace · Ruang Kerja HIMASIF\nHIMASIF · Sistem Informasi · Universitas Jember\nEmail otomatis; balasan ke alamat ini tidak dibaca.\n")
	if l.Base != "" {
		b.WriteString(l.Base + "\n")
	}
	return b.String()
}

// Colors of design B. Light first; the dark ones go in the style block
// for clients that honour prefers-color-scheme (Apple Mail, Outlook for
// Mac) and [data-ogsc]/[data-ogsb] (Outlook.com). Gmail's apps invert
// colors on their own.
const (
	cPage   = "#f7f5ef"
	cCard   = "#fffdf8"
	cSoft   = "#f4efe5"
	cLine   = "#e5dccb"
	cText   = "#28251f"
	cMuted  = "#6b6558"
	cIsland = "#000000"
	font    = `-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif`
)

// esc escapes text for HTML content and quoted attributes.
func esc(s string) string { return html.EscapeString(s) }

func (l Letter) asset(name string) string {
	return strings.TrimRight(l.Base, "/") + AssetPath + name
}

// html is the HTML part: tables and inline styles, so it holds in Gmail,
// Outlook (VML button) and Apple Mail. It is built from escaped strings
// rather than html/template, which drops the conditional comments that
// Outlook for Windows reads.
func (l Letter) html() string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	band := ""
	if l.Base != "" {
		band = fmt.Sprintf(`.band{background-image:url(%s)!important;background-color:#151411!important}`, esc(l.asset("band-sarang-gelap.png")))
	}
	w(`<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
<html lang="id" xmlns="http://www.w3.org/1999/xhtml" xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office">
<head>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="x-apple-disable-message-reformatting">
<meta name="format-detection" content="telephone=no, date=no, address=no, email=no">
<meta name="color-scheme" content="light dark">
<meta name="supported-color-schemes" content="light dark">
<title>%s</title>
<!--[if mso]><noscript><xml><o:OfficeDocumentSettings><o:PixelsPerInch>96</o:PixelsPerInch></o:OfficeDocumentSettings></xml></noscript><![endif]-->
<style>
:root{color-scheme:light dark;supported-color-schemes:light dark}
body{margin:0!important;padding:0!important;width:100%%!important;-webkit-text-size-adjust:100%%;-ms-text-size-adjust:100%%}
table,td{mso-table-lspace:0pt;mso-table-rspace:0pt;border-collapse:collapse}
img{border:0;outline:none;text-decoration:none;-ms-interpolation-mode:bicubic}
a[x-apple-data-detectors]{color:inherit!important;text-decoration:none!important}
@media screen and (max-width:620px){.wrap{width:100%%!important}.px{padding-left:20px!important;padding-right:20px!important}.h1{font-size:22px!important;line-height:28px!important}.stack{display:block!important;width:100%%!important;padding-right:0!important}}
@media (prefers-color-scheme:dark){.bg{background:#11110f!important;background-color:#11110f!important}.card{background:#1a1915!important;background-color:#1a1915!important;border-color:#3c382f!important}.tx{color:#efebe3!important}.mu{color:#b7b0a2!important}.ln{border-color:#3c382f!important}.soft{background:#24221c!important;background-color:#24221c!important;border-color:#3c382f!important}.btn{background:#d7c3a0!important;background-color:#d7c3a0!important;color:#1b1a16!important}%s}
[data-ogsc] .tx{color:#efebe3!important}[data-ogsc] .mu{color:#b7b0a2!important}[data-ogsc] .btn{background:#d7c3a0!important;background-color:#d7c3a0!important;color:#1b1a16!important}[data-ogsb] .bg{background:#11110f!important;background-color:#11110f!important}[data-ogsb] .card{background:#1a1915!important;background-color:#1a1915!important;border-color:#3c382f!important}[data-ogsb] .soft{background:#24221c!important;background-color:#24221c!important;border-color:#3c382f!important}
</style>
</head>
<body class="bg" style="margin:0;padding:0;background:%[3]s;background-color:%[3]s">
`, esc(l.Subject), band, cPage)
	// Preheader, padded so inbox lists don't fill the rest with body text.
	w(`<div style="display:none;font-size:1px;line-height:1px;max-height:0;max-width:0;opacity:0;overflow:hidden;mso-hide:all">%s%s</div>
`, esc(l.Preheader), strings.Repeat("&#8199;&#65279;&#847;", 40))
	w(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" class="bg" bgcolor="%[1]s" style="background:%[1]s;background-color:%[1]s">
<tr><td align="center" style="padding:32px 12px">
<!--[if mso]><table role="presentation" width="600" cellpadding="0" cellspacing="0" border="0"><tr><td><![endif]-->
<table role="presentation" class="wrap" width="600" cellpadding="0" cellspacing="0" border="0" style="width:600px;max-width:600px">
`, cPage)

	// The band: honeycomb behind Ace's island.
	if l.Base != "" {
		img := esc(l.asset("band-sarang.png"))
		w(`<tr><td class="band" align="center" background="%[1]s" bgcolor="%[2]s" style="background:%[2]s url(%[1]s) center top/600px 120px repeat-x;padding:40px 24px 28px 24px">`, img, cPage)
	} else {
		w(`<tr><td class="band" align="center" bgcolor="%[1]s" style="background:%[1]s;padding:40px 24px 28px 24px">`, cPage)
	}
	island := l.Island
	if island == "" {
		island = l.Heading
	}
	w(`<table role="presentation" cellpadding="0" cellspacing="0" border="0" align="center"><tr><td bgcolor="%[1]s" style="background:%[1]s;background-color:%[1]s;border-radius:24px;padding:12px 20px 12px 16px"><table role="presentation" cellpadding="0" cellspacing="0" border="0"><tr>`, cIsland)
	if l.Base != "" {
		w(`<td valign="middle" style="padding:0 12px 0 0"><img src="%s" width="27" height="16" alt="" style="display:block;width:27px;height:16px"></td>`, esc(l.asset("ace-eyes.png")))
	}
	w(`<td valign="middle" style="font-family:%s;font-size:15px;line-height:20px;font-weight:500;color:#ffffff">%s</td></tr></table></td></tr></table>`, font, esc(island))
	w(`<div class="mu" style="margin:14px 0 0 0;font-family:%s;font-size:12px;line-height:16px;color:%s">Ace · Space HIMASIF</div></td></tr>
`, font, cMuted)

	// The card.
	w(`<tr><td class="card px" style="background:%[1]s;background-color:%[1]s;border:1px solid %[2]s;border-radius:20px;padding:32px 32px 24px 32px">`, cCard, cLine)
	w(`<h1 class="tx h1" style="margin:0 0 14px 0;font-family:%s;font-size:24px;line-height:28px;font-weight:600;color:%s;letter-spacing:-0.01em">%s</h1>`, font, cText, esc(l.Heading))
	for _, p := range l.Paragraphs {
		w(`<p class="tx" style="margin:0 0 12px 0;font-family:%s;font-size:15px;line-height:24px;color:%s">%s</p>`, font, cText, esc(p))
	}
	if len(l.Stats) > 0 {
		w(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="margin:20px 0 8px 0"><tr>`)
		width := 100 / len(l.Stats)
		for i, s := range l.Stats {
			right := "8px"
			if i == len(l.Stats)-1 {
				right = "0"
			}
			w(`<td class="stack" width="%[1]d%%" valign="top" style="padding:0 %[2]s 8px 0"><table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" class="soft" style="background:%[3]s;border:1px solid %[4]s;border-radius:12px"><tr><td style="padding:14px 16px"><div class="tx" style="font-family:%[5]s;font-size:28px;line-height:32px;font-weight:600;color:%[6]s">%[7]s</div><div class="mu" style="font-family:%[5]s;font-size:13px;line-height:18px;color:%[8]s">%[9]s</div></td></tr></table></td>`,
				width, right, cSoft, cLine, font, cText, esc(s.Value), cMuted, esc(s.Label))
		}
		w(`</tr></table>`)
	}
	if len(l.Facts) > 0 {
		w(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" class="soft" style="margin:20px 0 4px 0;background:%s;border:1px solid %s;border-radius:12px"><tr><td style="padding:10px 18px"><table role="presentation" cellpadding="0" cellspacing="0" border="0">`, cSoft, cLine)
		for _, f := range l.Facts {
			w(`<tr><td class="mu" valign="top" style="padding:7px 16px 7px 0;font-family:%[1]s;font-size:13px;line-height:19px;color:%[2]s;white-space:nowrap">%[3]s</td><td class="tx" valign="top" style="padding:7px 0;font-family:%[1]s;font-size:14px;line-height:19px;color:%[4]s;word-break:break-word">%[5]s</td></tr>`,
				font, cMuted, esc(f.Label), cText, esc(f.Value))
		}
		w(`</table></td></tr></table>`)
	}
	if t := l.Table; t != nil && len(t.Rows) > 0 {
		w(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="margin:16px 0 0 0"><tr>`)
		for i, h := range t.Head {
			w(`<th align="%s" class="mu ln" style="padding:8px 0;border-bottom:1px solid %s;font-family:%s;font-size:12px;font-weight:500;color:%s">%s</th>`, align(i), cLine, font, cMuted, esc(h))
		}
		w(`</tr>`)
		for _, r := range t.Rows {
			w(`<tr>`)
			for i, c := range r {
				w(`<td align="%s" class="tx ln" style="padding:9px 0;border-bottom:1px solid %s;font-family:%s;font-size:14px;color:%s">%s</td>`, align(i), cLine, font, cText, esc(c))
			}
			w(`</tr>`)
		}
		w(`</table>`)
	}
	if bt := l.Button; bt != nil {
		u, label := esc(bt.URL), esc(bt.Label)
		// Outlook for Windows draws the VML pill; it needs a width.
		vml := 60 + 9*utf8.RuneCountInString(bt.Label)
		if vml < 200 {
			vml = 200
		}
		w(`<table role="presentation" cellpadding="0" cellspacing="0" border="0" style="margin:24px 0 16px 0"><tr><td>`)
		w(`<!--[if mso]><v:roundrect xmlns:v="urn:schemas-microsoft-com:vml" xmlns:w="urn:schemas-microsoft-com:office:word" href="%[1]s" style="height:48px;v-text-anchor:middle;width:%[3]dpx;" arcsize="50%%" stroke="f" fillcolor="%[4]s"><w:anchorlock/><center style="color:#ffffff;font-family:Segoe UI,Arial,sans-serif;font-size:15px;font-weight:bold;">%[2]s</center></v:roundrect><![endif]-->`, u, label, vml, cIsland)
		w(`<!--[if !mso]><!--><a href="%[1]s" class="btn" style="display:inline-block;background:%[3]s;background-color:%[3]s;color:#ffffff;font-family:%[4]s;font-size:15px;font-weight:600;line-height:20px;text-decoration:none;padding:14px 26px;border-radius:24px;mso-hide:all">%[2]s</a><!--<![endif]-->`, u, label, cIsland, font)
		w(`</td></tr></table>`)
		w(`<p class="mu" style="margin:0 0 18px 0;font-family:%[2]s;font-size:12px;line-height:18px;color:%[3]s;word-break:break-all">Tombol tidak bisa ditekan? Salin tautan ini: <a href="%[1]s" class="mu" style="color:%[3]s;text-decoration:underline">%[1]s</a></p>`, u, font, cMuted)
	}
	for _, n := range l.Notes {
		w(`<p class="mu" style="margin:0 0 8px 0;font-family:%s;font-size:13px;line-height:20px;color:%s">%s</p>`, font, cMuted, esc(n))
	}
	w("</td></tr>\n")

	// Footer.
	w(`<tr><td class="px" style="padding:24px 32px 8px 32px" align="center"><table role="presentation" cellpadding="0" cellspacing="0" border="0" align="center"><tr>`)
	if l.Base != "" {
		w(`<td valign="middle" style="padding:0 10px 0 0"><img src="%s" width="28" height="28" alt="HIMASIF" style="display:block;width:28px;height:28px"></td>`, esc(l.asset("himasif-mark.png")))
	}
	w(`<td valign="middle" class="mu" style="font-family:%s;font-size:12px;line-height:16px;color:%s">HIMASIF · Sistem Informasi · Universitas Jember</td></tr></table></td></tr>`, font, cMuted)
	w(`<tr><td class="px mu" align="center" style="padding:4px 32px 32px 32px;font-family:%s;font-size:12px;line-height:17px;color:%s">Email otomatis dari Space, ruang kerja pengurus HIMASIF. Balasan ke alamat ini tidak dibaca.`, font, cMuted)
	if l.Base != "" {
		host := strings.TrimPrefix(strings.TrimPrefix(strings.TrimRight(l.Base, "/"), "https://"), "http://")
		w(`<br><a href="%s" class="mu" style="color:%s;text-decoration:underline">%s</a>`, esc(l.Base), cMuted, esc(host))
	}
	w(`</td></tr>
</table>
<!--[if mso]></td></tr></table><![endif]-->
</td></tr></table>
</body>
</html>
`)
	return b.String()
}

// align puts a table's name column left and its numbers right.
func align(col int) string {
	if col == 0 {
		return "left"
	}
	return "right"
}
