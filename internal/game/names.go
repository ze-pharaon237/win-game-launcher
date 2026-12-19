package game

import (
	"html"
	"regexp"
	"strings"
	"unicode"
)

// NameFromFolder : "Hollow_Knight" -> "Hollow Knight", "WorldWarZ" -> "World War Z".
// Les noms collés ne sont découpés que s'ils ne contiennent aucun séparateur.
func NameFromFolder(folder string) string {
	name := strings.Join(strings.Fields(strings.ReplaceAll(folder, "_", " ")), " ")
	if strings.ContainsAny(name, " -.") {
		return name
	}
	return SplitCamel(name)
}

// SplitCamel coupe entre une minuscule et une majuscule, et entre une lettre et un chiffre.
func SplitCamel(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		if i > 0 {
			prev := rs[i-1]
			if (unicode.IsLower(prev) && unicode.IsUpper(r)) || (unicode.IsLetter(prev) && unicode.IsDigit(r)) {
				b.WriteRune(' ')
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Alnum garde uniquement lettres et chiffres en minuscules : "The Witcher 3" -> "thewitcher3".
func Alnum(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

// PlainText retire les balises et les entités HTML (&quot;…) d'un texte de boutique.
func PlainText(s string) string {
	s = htmlTagRe.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}
