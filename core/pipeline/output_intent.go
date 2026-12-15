package pipeline

import (
	"strings"
	"unicode"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

var createVerbs = map[string]struct{}{
	"tao": {}, "sinh": {}, "ve": {}, "render": {}, "generate": {}, "create": {}, "produce": {},
}

var exportVerbs = map[string]struct{}{
	"xuat": {}, "export": {},
}

var createNouns = map[string]contracts.OutputKind{
	"video": contracts.OutputVideo, "clip": contracts.OutputVideo, "mp4": contracts.OutputVideo,
	"anh": contracts.OutputImage, "hinh": contracts.OutputImage, "poster": contracts.OutputImage,
	"image": contracts.OutputImage, "png": contracts.OutputImage,
	"pdf": contracts.OutputFile, "xlsx": contracts.OutputFile, "docx": contracts.OutputFile,
	"excel": contracts.OutputFile, "csv": contracts.OutputFile,
}

var exportNouns = map[string]contracts.OutputKind{
	"video": contracts.OutputVideo, "clip": contracts.OutputVideo, "mp4": contracts.OutputVideo,
	"file": contracts.OutputFile, "tep": contracts.OutputFile,
	"pdf": contracts.OutputFile, "xlsx": contracts.OutputFile, "docx": contracts.OutputFile,
	"excel": contracts.OutputFile, "csv": contracts.OutputFile, "png": contracts.OutputImage,
}

const maxVerbNounGap = 5

func inferRequestedOutput(text string) contracts.OutputKind {
	words := strings.FieldsFunc(normalization.Fold(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for i, w := range words {
		var table map[string]contracts.OutputKind
		if _, ok := createVerbs[w]; ok {
			table = createNouns
		} else if _, ok := exportVerbs[w]; ok {
			table = exportNouns
		} else {
			continue
		}
		limit := min(len(words), i+1+maxVerbNounGap)
		for j := i + 1; j < limit; j++ {
			if kind, ok := table[words[j]]; ok {
				return kind
			}
		}
	}
	return ""
}

func requestedOutputOf(req contracts.AskRequest) contracts.OutputKind {
	if req.RequestedOutput != "" {
		return req.RequestedOutput
	}
	return inferRequestedOutput(req.Text)
}
