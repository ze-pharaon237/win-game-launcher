package steam

import (
	"fmt"
	"strings"
)

// Lecteur minimal du format texte VDF de Valve (libraryfolders.vdf, appmanifest_*.acf).
// Un nœud est soit une chaîne, soit un objet. Les clés sont mises en minuscules,
// car Steam lui-même n'est pas cohérent sur la casse ("AppState", "appid", "StateFlags").

type vdfNode map[string]any

func parseVDF(text string) (vdfNode, error) {
	p := &vdfParser{s: strings.TrimPrefix(text, "\ufeff")}
	return p.object(true)
}

type vdfParser struct {
	s   string
	pos int
}

func (p *vdfParser) skip() {
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			p.pos++
		case c == '/' && p.pos+1 < len(p.s) && p.s[p.pos+1] == '/':
			for p.pos < len(p.s) && p.s[p.pos] != '\n' {
				p.pos++
			}
		default:
			return
		}
	}
}

func (p *vdfParser) str() (string, error) {
	if p.pos >= len(p.s) || p.s[p.pos] != '"' {
		return "", fmt.Errorf("vdf: guillemet attendu à la position %d", p.pos)
	}
	p.pos++
	var b strings.Builder
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		switch c {
		case '\\':
			if p.pos+1 < len(p.s) {
				n := p.s[p.pos+1]
				switch n {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				default:
					b.WriteByte(n)
				}
				p.pos += 2
				continue
			}
			p.pos++
		case '"':
			p.pos++
			return b.String(), nil
		default:
			b.WriteByte(c)
			p.pos++
		}
	}
	return "", fmt.Errorf("vdf: chaîne non terminée")
}

func (p *vdfParser) object(top bool) (vdfNode, error) {
	node := vdfNode{}
	for {
		p.skip()
		if p.pos >= len(p.s) {
			if top {
				return node, nil
			}
			return nil, fmt.Errorf("vdf: accolade fermante manquante")
		}
		if p.s[p.pos] == '}' {
			if top {
				return nil, fmt.Errorf("vdf: accolade fermante en trop")
			}
			p.pos++
			return node, nil
		}
		key, err := p.str()
		if err != nil {
			return nil, err
		}
		key = strings.ToLower(key)
		p.skip()
		if p.pos < len(p.s) && p.s[p.pos] == '{' {
			p.pos++
			child, err := p.object(false)
			if err != nil {
				return nil, err
			}
			node[key] = child
			continue
		}
		val, err := p.str()
		if err != nil {
			return nil, err
		}
		node[key] = val
	}
}

func (n vdfNode) obj(key string) vdfNode {
	if v, ok := n[strings.ToLower(key)].(vdfNode); ok {
		return v
	}
	return nil
}

func (n vdfNode) str(key string) string {
	if v, ok := n[strings.ToLower(key)].(string); ok {
		return v
	}
	return ""
}
