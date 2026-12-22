package nlu

import (
	"regexp"
	"strconv"
	"strings"
)

var small = map[string]float64{
	"zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8,
	"nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15,
	"sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19, "twenty": 20, "thirty": 30,
	"forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90,
}

var (
	thousands = regexp.MustCompile(`(\d),(\d{3})\b`)
	junk      = regexp.MustCompile(`[^\p{L}\p{N}.' -]+`)
	dots      = regexp.MustCompile(`\.(\D|$)`)
	halfOf    = regexp.MustCompile(`\bhalf (?:an? |of an? )?` + units + `\b`)
	aHundred  = regexp.MustCompile(`\ban? (hundred|thousand)\b`)
	aUnit     = regexp.MustCompile(`\b(took|takes|bought|got|borrowed|add|put|gave) an? ` + units + `\b`)
)

// Normalize lowercases, drops punctuation and turns number words into digits.
func Normalize(text string) string {
	s := strings.ToLower(strings.ReplaceAll(text, "’", "'"))
	for thousands.MatchString(s) {
		s = thousands.ReplaceAllString(s, "$1$2")
	}
	s = dots.ReplaceAllString(junk.ReplaceAllString(s, " "), " $1")
	s = halfOf.ReplaceAllString(s, "0.5 $1")
	s = aHundred.ReplaceAllString(s, "one $1")
	s = aUnit.ReplaceAllString(s, "$1 1 $2")
	return digits(strings.Fields(s))
}

func digits(words []string) string {
	var out []string
	for i := 0; i < len(words); {
		v, n := number(words[i:])
		if n == 0 {
			out = append(out, words[i])
			i++
			continue
		}
		out = append(out, strconv.FormatFloat(v, 'f', -1, 64))
		i += n
	}
	return strings.Join(out, " ")
}

// number reads a number phrase at the start of words and says how many it used.
func number(words []string) (value float64, used int) {
	var total, group float64
	last := 1000.0 // size of the previous small number, so "two three" stays two numbers
	for i := 0; i < len(words); i++ {
		parts := strings.Split(words[i], "-")
		if w := words[i]; w == "and" && used > 0 && i+1 < len(words) && last >= 100 {
			if _, ok := small[strings.Split(words[i+1], "-")[0]]; ok {
				continue
			}
			break
		} else if w == "hundred" && used > 0 && group > 0 && group < 100 {
			group, last, used = group*100, 100, i+1
			continue
		} else if w == "thousand" && used > 0 && group > 0 {
			total, group, last, used = total+group*1000, 0, 1000, i+1
			continue
		}
		if f, err := strconv.ParseFloat(words[i], 64); err == nil && used == 0 && f >= 0 {
			group, last, used = f, 1, i+1 // allows "2 hundred", "5 thousand"
			continue
		}
		ok := true
		for _, p := range parts {
			v, found := small[p]
			fits := last >= 100 || (last >= 20 && last < 100 && v > 0 && v < 10)
			if !found || !fits {
				ok = false
				break
			}
			group += v
			if last = v; v == 0 {
				last = 1
			}
		}
		if !ok {
			break
		}
		used = i + 1
	}
	return total + group, used
}
