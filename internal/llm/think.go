package llm

import "strings"

const thinkOpen = "<think>"
const thinkClose = "</think>"

// thinkParser splits a raw content stream into thinking vs response tokens.
// Models like deepseek-r1 emit <think>...</think> inline in the content stream.
type thinkParser struct {
	buf     strings.Builder
	inThink bool
}

// feed accepts a raw token and returns (thinkText, responseText).
// Either or both may be empty for a given token.
func (p *thinkParser) feed(raw string) (think, response string) {
	p.buf.WriteString(raw)
	s := p.buf.String()
	p.buf.Reset()

	var thinkB, respB strings.Builder

	for len(s) > 0 {
		if !p.inThink {
			idx := strings.Index(s, thinkOpen)
			if idx < 0 {
				// No opening tag; check if a partial tag is buffered at the end.
				if cut := partialPrefixSuffix(s, thinkOpen); cut >= 0 {
					respB.WriteString(s[:cut])
					p.buf.WriteString(s[cut:])
				} else {
					respB.WriteString(s)
				}
				break
			}
			respB.WriteString(s[:idx])
			p.inThink = true
			s = s[idx+len(thinkOpen):]
		} else {
			idx := strings.Index(s, thinkClose)
			if idx < 0 {
				if cut := partialPrefixSuffix(s, thinkClose); cut >= 0 {
					thinkB.WriteString(s[:cut])
					p.buf.WriteString(s[cut:])
				} else {
					thinkB.WriteString(s)
				}
				break
			}
			thinkB.WriteString(s[:idx])
			p.inThink = false
			s = s[idx+len(thinkClose):]
		}
	}
	return thinkB.String(), respB.String()
}

// partialPrefixSuffix returns the index in s where a possible partial tag match
// starts (i.e. s ends with a prefix of tag), or -1 if no partial match.
func partialPrefixSuffix(s, tag string) int {
	for l := len(tag) - 1; l > 0; l-- {
		if strings.HasSuffix(s, tag[:l]) {
			return len(s) - l
		}
	}
	return -1
}
