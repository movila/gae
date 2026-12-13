package normalize

import (
	"path"
	"regexp"
	"strings"
)

var (
	literalTransferPath = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	transferOption      = regexp.MustCompile(`^-[RrapfHinPsLv]+$`)
)

// transferTargets adds possible nested destinations for literal copies, moves and
// links. An existing directory can receive the source's basename. We cannot
// determine its type from command text, so the explicit destination and all
// original operands stay in the path list.
func transferTargets(toks []string) []string {
	if len(toks) < 3 {
		return nil
	}
	switch path.Base(toks[0]) {
	case "cp", "mv", "ln":
	default:
		return nil
	}

	i := 1
	for i < len(toks) && strings.HasPrefix(toks[i], "-") {
		flag := toks[i]
		i++
		if flag == "--" {
			break
		}
		switch flag {
		case "--recursive", "--archive", "--force", "--verbose", "--symbolic-link":
			continue
		}
		if !transferOption.MatchString(flag) {
			return nil
		}
	}

	files := toks[i:]
	if len(files) < 2 {
		return nil
	}
	for _, f := range files {
		if strings.HasPrefix(f, "-") || !literalTransferPath.MatchString(f) {
			return nil
		}
	}

	target := files[len(files)-1]
	var nested []string
	for _, source := range files[:len(files)-1] {
		base := path.Base(source)
		if base != "." && base != ".." && base != "/" {
			nested = append(nested, path.Join(target, base))
		}
	}
	return nested
}
