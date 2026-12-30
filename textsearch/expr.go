package textsearch

import (
	"regexp/syntax"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// shared writes expressions so that rg and every grep -E find at least the lines Go finds: from letters, signs, small
// classes, groups, choices, repetitions and the ends of a line. More lines are fine. Which of these lines count, the package judges itself.
type shared struct {
	strings.Builder
	exact bool
}

// write returns false for an expression that a program might read differently.
func (s *shared) write(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpLiteral:
		if s.exact && re.Flags&syntax.FoldCase != 0 {
			return false
		}
		for _, r := range re.Rune {
			if !s.letter(r) {
				return false
			}
		}
		return true
	case syntax.OpCharClass:
		return s.class(re.Rune)
	case syntax.OpBeginText, syntax.OpBeginLine:
		s.WriteString("^")
		return true
	case syntax.OpEndText, syntax.OpEndLine:
		// Programs differ on the carriage return of CRLF, so the end stands for nothing here.
		s.WriteString("()")
		return true
	case syntax.OpCapture:
		return s.group(re.Sub[0])
	case syntax.OpStar, syntax.OpPlus, syntax.OpQuest, syntax.OpRepeat:
		if !s.group(re.Sub[0]) {
			return false
		}
		switch re.Op {
		case syntax.OpStar:
			s.WriteString("*")
		case syntax.OpPlus:
			s.WriteString("+")
		case syntax.OpQuest:
			s.WriteString("?")
		default:
			s.WriteString("{" + strconv.Itoa(re.Min) + ",")
			if re.Max >= 0 {
				s.WriteString(strconv.Itoa(re.Max))
			}
			s.WriteString("}")
		}
		return true
	case syntax.OpConcat:
		for _, sub := range re.Sub {
			if !s.group(sub) {
				return false
			}
		}
		return true
	case syntax.OpAlternate:
		for i, sub := range re.Sub {
			if i > 0 {
				s.WriteString("|")
			}
			if !s.write(sub) {
				return false
			}
		}
		return true
	}
	return false
}

func (s *shared) group(re *syntax.Regexp) bool {
	s.WriteString("(")
	ok := s.write(re)
	s.WriteString(")")
	return ok
}

// letter names every spelling where one is beyond ASCII, as not every program knows them all.
func (s *shared) letter(r rune) bool {
	spellings, beyond := []rune{r}, r > unicode.MaxASCII
	for other := unicode.SimpleFold(r); other != r; other = unicode.SimpleFold(other) {
		spellings, beyond = append(spellings, other), beyond || other > unicode.MaxASCII
	}
	if s.exact || !beyond || len(spellings) == 1 {
		return s.sign(r)
	}
	s.WriteString("(")
	for i, one := range spellings {
		if i > 0 {
			s.WriteString("|")
		}
		if !s.sign(one) {
			return false
		}
	}
	s.WriteString(")")
	return true
}

func (s *shared) sign(r rune) bool {
	if !unicode.IsGraphic(r) && r != '\t' || r == utf8.RuneError {
		return false
	}
	if strings.ContainsRune(`\.+*?()|[{^$`, r) {
		s.WriteByte('\\')
	}
	s.WriteRune(r)
	return true
}

// class takes the ranges within the digits, the small and the large letters, and single signs.
func (s *shared) class(ranges []rune) bool {
	s.WriteString("(")
	for i := 0; i < len(ranges); i += 2 {
		if i > 0 {
			s.WriteString("|")
		}
		from, to := ranges[i], ranges[i+1]
		within := func(first, last rune) bool { return first <= from && to <= last }
		switch {
		case from == to:
			if !s.sign(from) {
				return false
			}
		case within('0', '9') || within('a', 'z') || within('A', 'Z'):
			s.WriteString("[" + string(from) + "-" + string(to) + "]")
		default:
			return false
		}
	}
	s.WriteString(")")
	return len(ranges) > 0
}
